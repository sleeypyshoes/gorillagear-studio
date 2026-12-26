import AVFoundation

/// The microphones and the speaker, for PiPrompter. The other end is ../../android/runtime/sounddevice.py, which says how they
/// talk; SoundDoor.kt is the same for Android. Each caller has a thread of its own, which this runs on.
enum SoundDoor {
    private struct Refused: Error { let why: String }

    static func answer(_ caller: Int32) {
        defer { close(caller) }
        guard let asked = line(caller).flatMap({ try? JSONSerialization.jsonObject(with: $0) }) as? [String: Any] else { return }
        do {
            switch asked["do"] as? String {
            case "list": say(caller, ["devices": try devices()])
            case "listen": try listen(caller, asked)
            case "play": try play(caller, asked)
            default: break
            }
        } catch {
            say(caller, ["error": (error as? Refused)?.why ?? error.localizedDescription])
        }
    }

    // MARK: talking

    private static func line(_ from: Int32) -> Data? {
        var text = Data(), c: UInt8 = 0
        while text.count < 4096 {
            guard read(from, &c, 1) == 1 else { return nil }
            if c == 10 { break }
            text.append(c)
        }
        return text
    }

    private static func say(_ to: Int32, _ what: [String: Any]) {
        guard var text = try? JSONSerialization.data(withJSONObject: what) else { return }
        text.append(10)
        _ = text.withUnsafeBytes { send(to, $0) }
    }

    private static func send(_ to: Int32, _ bytes: UnsafeRawBufferPointer) -> Bool {
        var done = 0
        while done < bytes.count {
            let n = write(to, bytes.baseAddress! + done, bytes.count - done)
            if n <= 0 { return false }
            done += n
        }
        return true
    }

    // MARK: what there is

    private static func session() throws -> AVAudioSession {
        let s = AVAudioSession.sharedInstance()
        if s.category != .playAndRecord {
            try s.setCategory(.playAndRecord, mode: .default, options: [.defaultToSpeaker, .allowBluetoothA2DP, .mixWithOthers])
        }
        try s.setActive(true)
        return s
    }

    private static func devices() throws -> [[String: Any]] {
        let inputs = (try session().availableInputs ?? [])
            // One that was plugged in is meant to be used
            .sorted { $0.portType != .builtInMic && $1.portType == .builtInMic }
        return inputs.map {
            ["name": $0.portType == .builtInMic ? "This phone's microphone" : $0.portName, "id": $0.uid, "in": 1, "out": 0, "rate": 48000]
        } + [["name": "Speaker or headphones", "id": "out", "in": 0, "out": 2, "rate": 48000]]
    }

    private static func allowed() -> Bool {
        if AVAudioApplication.shared.recordPermission == .undetermined {
            let answered = DispatchSemaphore(value: 0)
            AVAudioApplication.requestRecordPermission { _ in answered.signal() }
            answered.wait()
        }
        return AVAudioApplication.shared.recordPermission == .granted
    }

    // MARK: listening

    private static func listen(_ caller: Int32, _ asked: [String: Any]) throws {
        guard allowed() else { throw Refused(why: "Studio isn't allowed to use the microphone. Allow it in the iPhone's Settings, under Apps") }
        let rate = asked["rate"] as? Double ?? 48000, channels = asked["channels"] as? Int ?? 1
        let s = try session()
        if let id = asked["device"] as? String, let port = s.availableInputs?.first(where: { $0.uid == id }) { try s.setPreferredInput(port) }
        let engine = AVAudioEngine()
        let heard = engine.inputNode.outputFormat(forBus: 0)
        guard heard.sampleRate > 0, heard.channelCount > 0,
              let wanted = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: rate, channels: AVAudioChannelCount(channels), interleaved: true),
              let converter = AVAudioConverter(from: heard, to: wanted) else { throw Refused(why: "The microphone couldn't be opened") }

        engine.inputNode.installTap(onBus: 0, bufferSize: AVAudioFrameCount(heard.sampleRate / 50), format: heard) { buffer, _ in
            let room = AVAudioFrameCount(Double(buffer.frameLength) * rate / heard.sampleRate) + 64
            guard let out = AVAudioPCMBuffer(pcmFormat: wanted, frameCapacity: room) else { return }
            var given = false
            converter.convert(to: out, error: nil) { _, status in
                status.pointee = given ? .noDataNow : .haveData
                defer { given = true }
                return given ? nil : buffer
            }
            guard out.frameLength > 0, let samples = out.int16ChannelData else { return }
            _ = send(caller, UnsafeRawBufferPointer(start: samples[0], count: Int(out.frameLength) * channels * 2))
        }
        defer {
            engine.inputNode.removeTap(onBus: 0)
            engine.stop()
        }
        say(caller, ["ok": true, "latency": s.inputLatency + s.ioBufferDuration])
        guard line(caller) != nil else { return }        // "go"
        // A microphone was plugged in or pulled out: hung up on, and PiPrompter opens it again as it is now
        let changed = NotificationCenter.default.addObserver(forName: .AVAudioEngineConfigurationChange, object: engine, queue: nil) { _ in
            shutdown(caller, SHUT_RDWR)
        }
        defer { NotificationCenter.default.removeObserver(changed) }
        try engine.start()
        var c: UInt8 = 0
        while read(caller, &c, 1) == 1 {}                // until the other end has had enough
    }

    // MARK: playing

    private static func play(_ caller: Int32, _ asked: [String: Any]) throws {
        let rate = asked["rate"] as? Double ?? 48000, channels = asked["channels"] as? Int ?? 1
        _ = try session()
        guard let format = AVAudioFormat(standardFormatWithSampleRate: rate, channels: AVAudioChannelCount(channels)) else { throw Refused(why: "Invalid sample rate") }
        let engine = AVAudioEngine(), player = AVAudioPlayerNode()
        engine.attach(player)
        engine.connect(player, to: engine.mainMixerNode, format: format)
        try engine.start()
        player.play()
        defer { engine.stop() }
        say(caller, ["ok": true])

        let frame = channels * 2, piece = Int(rate / 50) * frame
        let pieces = max(4, Int((asked["latency"] as? Double ?? 0.1) * 50))
        let room = DispatchSemaphore(value: pieces)
        var kept = [UInt8](repeating: 0, count: piece), have = 0, over = false
        while !over {
            let n = kept.withUnsafeMutableBytes { read(caller, $0.baseAddress! + have, piece - have) }
            if n <= 0 { over = true } else { have += n }
            let frames = have / frame
            guard frames > 0, over || have == piece, let out = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(frames)) else { continue }
            out.frameLength = AVAudioFrameCount(frames)
            kept.withUnsafeBytes { bytes in
                let samples = bytes.bindMemory(to: Int16.self)
                for c in 0..<channels { for f in 0..<frames { out.floatChannelData![c][f] = Float(samples[f * channels + c]) / 32768 } }
            }
            have = 0
            room.wait()
            player.scheduleBuffer(out, completionCallbackType: .dataPlayedBack) { _ in room.signal() }
        }
        for _ in 0..<pieces { _ = room.wait(timeout: .now() + 3) }       // the last of it is heard
        for _ in 0..<pieces { room.signal() }                             // a semaphore must end as full as it began
    }
}
