import AVFoundation
import CoreImage
import UIKit

/// This device's own camera, for Multicam. The other end is ../engines/own_camera.py, which says how they talk. The camera is open
/// for as long as that end holds the line, and each caller has a thread of its own, which this runs on.
enum OwnCamera {
    /// Where finished clips go, laid out as a camera's card is, for PiPrompter to put with their session.
    static var clips = URL(fileURLWithPath: NSTemporaryDirectory())

    static func answer(_ caller: Int32) {
        let line = Line(caller)
        defer { line.hangUp() }
        #if targetEnvironment(simulator)
        let camera: Filming = PretendCamera()
        #else
        let camera: Filming = DeviceCamera()
        #endif
        camera.changed = { line.say(["camera": $0.json()]) }
        camera.pictured = { line.show($0) }
        keepWhatWasCutOff()
        camera.open()
        defer { camera.close() }
        while let asked = line.next() {
            let n = asked["n"] as? Int ?? 0
            do {
                var note: String?
                switch asked["do"] as? String {
                case "record": try camera.record(asked["on"] as? Bool ?? false)
                case "set": note = try camera.set(asked["key"] as? String ?? "", asked["value"] as? String ?? "")
                default: throw Refused(why: "The camera doesn't know that")
                }
                line.say(note.map { ["n": n, "note": $0] } ?? ["n": n])
            } catch {
                line.say(["n": n, "error": (error as? Refused)?.why ?? error.localizedDescription])
            }
        }
    }

    struct Refused: Error { let why: String }

    /// Our end of the pair of sockets. A picture is only written when the one before it has gone.
    private final class Line {
        private let to: Int32, lock = NSLock()
        private var open = true
        private var had = Data()
        init(_ to: Int32) { self.to = to }

        func next() -> [String: Any]? {
            while true {
                if let end = had.firstIndex(of: 10) {
                    let text = had[had.startIndex..<end]
                    had = Data(had[(end + 1)...])
                    if let asked = (try? JSONSerialization.jsonObject(with: text)) as? [String: Any] { return asked }
                    continue
                }
                var some = [UInt8](repeating: 0, count: 4096)
                let n = read(to, &some, some.count)
                guard n > 0, had.count < 65536 else { return nil }
                had.append(contentsOf: some[0..<n])
            }
        }

        func say(_ what: [String: Any]) {
            guard let text = try? JSONSerialization.data(withJSONObject: what) else { return }
            lock.lock()
            defer { lock.unlock() }
            send("J", text)
        }

        func show(_ jpeg: Data) {
            guard lock.try() else { return }
            defer { lock.unlock() }
            send("P", jpeg)
        }

        private func send(_ kind: Character, _ data: Data) {
            guard open else { return }
            var all = Data([kind.asciiValue!])
            withUnsafeBytes(of: UInt32(data.count).bigEndian) { all.append(contentsOf: $0) }
            all.append(data)
            all.withUnsafeBytes { bytes in
                var done = 0
                while done < bytes.count {
                    let n = write(to, bytes.baseAddress! + done, bytes.count - done)
                    if n <= 0 { open = false; return }
                    done += n
                }
            }
        }

        func hangUp() {
            shutdown(to, SHUT_RDWR)         // before the lock: a picture may be on its way to someone who has gone
            lock.lock()
            open = false
            close(to)
            lock.unlock()
        }
    }

    // MARK: files

    private static var folder: URL { clips.appendingPathComponent("M4ROOT/CLIP") }
    /// Where a clip is while it is being recorded: out of the way until it is whole.
    private static var unfinished: URL { FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("recording") }
    fileprivate static var filming = false

    fileprivate static func newClip() throws -> URL {
        try FileManager.default.createDirectory(at: unfinished, withIntermediateDirectories: true)
        let when = DateFormatter()
        when.locale = Locale(identifier: "en_US_POSIX")
        when.dateFormat = "yyyyMMdd-HHmmss"
        return unfinished.appendingPathComponent("\(UIDevice.current.model)-\(when.string(from: Date())).mov")
    }

    /// Dated when it ended, as a camera's clips are.
    fileprivate static func finished(_ clip: URL) throws {
        let files = FileManager.default
        try files.createDirectory(at: folder, withIntermediateDirectories: true)
        var to = folder.appendingPathComponent(clip.lastPathComponent), n = 2
        while files.fileExists(atPath: to.path) {
            to = folder.appendingPathComponent("\(clip.deletingPathExtension().lastPathComponent)-\(n).mov")
            n += 1
        }
        try files.moveItem(at: clip, to: to)
        print("FILMED \(to.lastPathComponent)")
    }

    /// The app was ended in the middle of a recording. The file is written so that it can be read up to its last ten seconds.
    private static func keepWhatWasCutOff() {
        guard !filming, let left = try? FileManager.default.contentsOfDirectory(at: unfinished, includingPropertiesForKeys: [.fileSizeKey]) else { return }
        for clip in left {
            if (try? clip.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0 > 100_000 { try? finished(clip) } else { try? FileManager.default.removeItem(at: clip) }
        }
    }
}

/// How the camera is, in the shape Multicam has for every camera (CameraState in multicam/cameras/base.py).
struct CameraNow {
    var ready = false, recording = false
    var note: String? = "opening the camera"
    var lens = "Front", lenses: [String] = []
    /// The lenses of that side, if it has more than one, and whether they can only be changed between recordings
    var zoom = "1×", zooms: [String] = [], zoomRests = true
    var resolution = "1080p", resolutions: [String] = []
    var rate = "25", rates: [String] = []
    var preview = "Balanced"
    var width = 0, height = 0
    var battery: Int?, charging: Bool?

    /// Roughly what a minute takes, for the time left
    private var megabits: Double { (["4K": 30.0, "1080p": 9.0][resolution] ?? 5) * ((Double(rate) ?? 25) > 30 ? 1.6 : 1) }

    func json() -> [String: Any] {
        func none(_ what: Any?) -> Any { what ?? NSNull() }
        let name = "This \(UIDevice.current.model)"
        let room = try? OwnCamera.clips.deletingLastPathComponent().resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey, .volumeTotalCapacityKey])
        var storage: Any = NSNull()
        if let free = room?.volumeAvailableCapacityForImportantUsage {
            let minutes = Double(free) * 8 / (megabits * 1e6) / 60
            storage = ["minutes": (minutes * 10).rounded() / 10, "free_gb": (Double(free) / 1e8).rounded() / 10,
                       "total_gb": none(room?.volumeTotalCapacity.map { (Double($0) / 1e8).rounded() / 10 }), "approx": true, "bitrate_mbps": megabits,
                       "shots": NSNull(), "status": NSNull(), "slot": NSNull(), "note": NSNull(),
                       "level": minutes < 3 ? "critical" : minutes < 10 ? "low" : "ok"] as [String: Any]
        }
        func choice(_ key: String, _ label: String, _ group: String, _ value: String, _ options: [String], hint: String?, locked: Bool) -> [String: Any] {
            ["key": key, "label": label, "group": group, "type": "choice", "value": value, "options": options, "min": NSNull(), "max": NSNull(),
             "step": NSNull(), "readonly": locked, "hint": none(hint)]
        }
        var extra = [choice("lens", "Camera", "Image", lens, lenses, hint: recording ? "Stop recording to change camera" : nil, locked: recording)]
        if zooms.count > 1 {
            let rests = recording && zoomRests
            extra.append(choice("lens_zoom", "Lens", "Image", zoom, zooms, hint: rests ? "Stop recording to change lens" : nil, locked: rests))
        }
        extra.append(choice("preview_quality", "Preview quality", "Preview", preview, ["Full", "Balanced", "Light", "Minimal"],
                            hint: "Only the live picture. The recording is always at full quality.", locked: false))
        return ["name": name, "driver": "own", "driver_label": name, "state": [
            "connected": ready, "connecting": !ready, "error": NSNull(), "note": none(note), "model": UIDevice.current.model,
            "recording": recording, "recording_unsure": NSNull(), "recording_known": true,
            "battery": none(battery), "charging": none(charging), "storage": storage, "width": width, "height": height,
            "settings": ["resolution": resolution, "frame_rate": rate], "options": ["resolution": resolutions, "frame_rate": rates],
            "extra": extra,
        ] as [String: Any]]
    }

    /// Multicam's own names, as on the Android app: half size?, pictures a second, JPEG quality
    var picture: (half: Bool, fps: Double, quality: Double) {
        switch preview {
        case "Full": return (false, 30, 0.85)
        case "Light": return (true, 15, 0.8)
        case "Minimal": return (true, 10, 0.65)
        default: return (false, 20, 0.7)
        }
    }
}

extension OwnCamera {
    /// The cameras of this device, for Multicam's "Add a camera": each side, and its lenses if it has more than one. Needs no permission
    static var there: String {
        #if targetEnvironment(simulator)
        let all = PretendCamera.there
        #else
        let all = Dictionary(uniqueKeysWithValues: DeviceCamera.sides.compactMap { side -> (String, [String])? in
            let some = DeviceCamera.lenses(side.at)
            return some.isEmpty ? nil : (side.name, some.count > 1 ? some.map(\.name) : [])
        })
        #endif
        return (try? JSONSerialization.data(withJSONObject: all)).flatMap { String(data: $0, encoding: .utf8) } ?? "{}"
    }
}

protocol Filming: AnyObject {
    var changed: (CameraNow) -> Void { get set }
    var pictured: (Data) -> Void { get set }
    func open()
    func close()
    /// Returns once the recording has really started, or the file is finished.
    func record(_ on: Bool) throws
    func set(_ key: String, _ value: String) throws -> String?
}

private func kept(_ key: String, _ or: String) -> String { UserDefaults.standard.string(forKey: "camera." + key) ?? or }
private func keep(_ key: String, _ value: String) { UserDefaults.standard.set(value, forKey: "camera." + key) }

// MARK: - the real one

private final class DeviceCamera: NSObject, Filming, AVCaptureVideoDataOutputSampleBufferDelegate, AVCaptureFileOutputRecordingDelegate {
    var changed: (CameraNow) -> Void = { _ in }
    var pictured: (Data) -> Void = { _ in }

    private static let sizes: [(name: String, preset: AVCaptureSession.Preset)] = [("4K", .hd4K3840x2160), ("1080p", .hd1920x1080), ("720p", .hd1280x720)]
    static let sides: [(name: String, at: AVCaptureDevice.Position)] = [("Front", .front), ("Back", .back)]
    /// A lens as people know it: the camera it is, or the zoom at which a camera made of several goes over to it
    struct Lens { let name: String, device: AVCaptureDevice, zoom: CGFloat }

    /// Everything but the pictures happens on this queue, one thing at a time
    private let queue = DispatchQueue(label: "camera"), pictures = DispatchQueue(label: "camera pictures", qos: .userInitiated)
    private let session = AVCaptureSession(), film = AVCaptureMovieFileOutput(), live = AVCaptureVideoDataOutput()
    private var input: AVCaptureDeviceInput?
    private var turning: AVCaptureDevice.RotationCoordinator?, watching: NSKeyValueObservation?
    private var watchers: [NSObjectProtocol] = []
    private var over = false
    private var starting: ((OwnCamera.Refused?) -> Void)?, stopping: ((OwnCamera.Refused?) -> Void)?
    private var keepAlive = UIBackgroundTaskIdentifier.invalid

    private let nowLock = NSLock()
    private var kept_ = CameraNow()
    private var now: CameraNow {
        get { nowLock.lock(); defer { nowLock.unlock() }; return kept_ }
        set { nowLock.lock(); kept_ = newValue; nowLock.unlock(); changed(newValue) }
    }

    // MARK: opening

    func open() {
        guard allowed() else {
            now.note = "Studio isn't allowed to use the camera. Allow it in Settings, under Apps"
            return
        }
        let hears = SoundDoor.allowed()
        queue.sync {
            var n = now
            n.lenses = Self.sides.filter { !Self.lenses($0.at).isEmpty }.map(\.name)
            n.lens = kept("lens", "Front")
            if !n.lenses.contains(n.lens) { n.lens = n.lenses.first ?? "" }
            now = n
            guard !n.lenses.isEmpty else { now.note = "This device has no camera"; return }

            // PiPrompter may be listening at the same time: both go by the sound as the app has set it (SoundDoor), and neither changes it
            session.automaticallyConfiguresApplicationAudioSession = false
            session.beginConfiguration()
            if hears, (try? SoundDoor.session()) != nil, let microphone = AVCaptureDevice.default(for: .audio),
               let sound = try? AVCaptureDeviceInput(device: microphone), session.canAddInput(sound) { session.addInput(sound) }
            if session.canAddOutput(film) { session.addOutput(film) }
            live.alwaysDiscardsLateVideoFrames = true
            live.automaticallyConfiguresOutputBufferDimensions = false
            live.deliversPreviewSizedOutputBuffers = true           // or the live picture of a 4K recording would be 4K
            live.setSampleBufferDelegate(self, queue: pictures)
            if session.canAddOutput(live) { session.addOutput(live) }
            session.commitConfiguration()
            watch()
            do { _ = try choose(n.lens, kept("zoom.\(n.lens)", "1×"), kept("resolution", "1080p"), kept("rate", Self.usual)) } catch {
                now.note = (error as? OwnCamera.Refused)?.why ?? error.localizedDescription
                return
            }
            session.startRunning()
            ready()
        }
        battery()
    }

    /// Mains lights flicker at half the frame rate they are filmed at, so it goes by the country's
    private static var usual: String {
        ["US", "CA", "MX", "BR", "JP", "KR", "TW", "PH", "CO", "PE", "VE"].contains(Locale.current.region?.identifier ?? "") ? "30" : "25"
    }

    private func allowed() -> Bool {
        if AVCaptureDevice.authorizationStatus(for: .video) == .notDetermined {
            let answered = DispatchSemaphore(value: 0)
            AVCaptureDevice.requestAccess(for: .video) { _ in answered.signal() }
            answered.wait()
        }
        return AVCaptureDevice.authorizationStatus(for: .video) == .authorized
    }

    /// The lenses on one side, widest first. Where the system has them as one camera, that is used: it changes lens in the middle of a recording
    static func lenses(_ at: AVCaptureDevice.Position) -> [Lens] {
        func first(_ kind: AVCaptureDevice.DeviceType) -> AVCaptureDevice? { AVCaptureDevice.default(kind, for: .video, position: at) }
        for kind in [AVCaptureDevice.DeviceType.builtInTripleCamera, .builtInDualWideCamera, .builtInDualCamera] {
            guard let whole = first(kind) else { continue }
            let from = [1] + whole.virtualDeviceSwitchOverVideoZoomFactors.map { CGFloat($0.doubleValue) }, parts = whole.constituentDevices
            guard from.count == parts.count, let usual = parts.firstIndex(where: { $0.deviceType == .builtInWideAngleCamera }) else { continue }
            return from.map { Lens(name: String(format: "%g×", (Double($0 / from[usual]) * 10).rounded() / 10), device: whole, zoom: $0) }
        }
        let wider = first(.builtInUltraWideCamera).map { Lens(name: at == .front ? "Wide" : "0.5×", device: $0, zoom: 1) }
        let usual = first(.builtInWideAngleCamera).map { Lens(name: "1×", device: $0, zoom: 1) }
        return [wider, usual].compactMap { $0 }
    }

    /// Goes over to a side, lens, size and frame rate, or the nearest that camera can do. Returns what to say of it. On the queue.
    private func choose(_ side: String, _ zoom: String, _ size: String, _ rate: String) throws -> String? {
        let some = Self.sides.first { $0.name == side }.map { Self.lenses($0.at) } ?? []
        guard let lens = some.first(where: { $0.name == zoom }) ?? some.first(where: { $0.name == "1×" }) ?? some.first else {
            throw OwnCamera.Refused(why: "This device has no such camera")
        }
        let camera = lens.device
        var note: String?
        session.beginConfiguration()
        defer { session.commitConfiguration() }
        if input?.device != camera {
            let new = try AVCaptureDeviceInput(device: camera), old = input
            if let old { session.removeInput(old) }
            session.sessionPreset = .high               // one both cameras can do, while they change places
            guard session.canAddInput(new) else {
                if let old { session.addInput(old) }
                throw OwnCamera.Refused(why: "The \(side.lowercased()) camera can't be opened")
            }
            session.addInput(new)
            input = new
            turning = AVCaptureDevice.RotationCoordinator(device: camera, previewLayer: nil)
            watching = turning?.observe(\.videoRotationAngleForHorizonLevelCapture, options: [.initial, .new]) { [weak self] _, _ in self?.queue.async { self?.turned() } }
        }
        let can = Self.sizes.filter { session.canSetSessionPreset($0.preset) }
        guard let new = can.first(where: { $0.name == size }) ?? can.first(where: { $0.name == "1080p" }) ?? can.first else { throw OwnCamera.Refused(why: "This camera can't film") }
        if new.name != size { note = "This camera records up to \(new.name)" }
        session.sessionPreset = new.preset
        if film.connection(with: .video) != nil, film.availableVideoCodecTypes.contains(.hevc) {
            film.setOutputSettings([AVVideoCodecKey: AVVideoCodecType.hevc], for: film.connection(with: .video)!)
        }

        let most = camera.activeFormat.videoSupportedFrameRateRanges.map(\.maxFrameRate).max() ?? 30
        let rates = [24.0, 25, 30, 50, 60].filter { $0 <= most }
        let wanted = Double(rate).flatMap { rates.contains($0) ? $0 : nil } ?? 25
        if String(Int(wanted)) != rate { note = note ?? "This camera can't do \(rate) at \(new.name)" }
        try camera.lockForConfiguration()
        camera.activeVideoMinFrameDuration = CMTime(value: 1, timescale: CMTimeScale(wanted))
        camera.activeVideoMaxFrameDuration = CMTime(value: 1, timescale: CMTimeScale(wanted))
        camera.videoZoomFactor = min(lens.zoom, camera.maxAvailableVideoZoomFactor)     // last: a change of size puts it back to the widest
        camera.unlockForConfiguration()
        turned()

        var n = now
        (n.lens, n.resolution, n.rate) = (side, new.name, String(Int(wanted)))
        (n.zoom, n.zooms, n.zoomRests) = (lens.name, some.count > 1 ? some.map(\.name) : [], !camera.isVirtualDevice)
        (n.resolutions, n.rates) = (can.map(\.name), rates.map { String(Int($0)) })
        now = n
        return note
    }

    /// The right way up, however the device is held. A recording keeps the way up it began with. On the queue.
    private func turned() {
        guard let angle = turning?.videoRotationAngleForHorizonLevelCapture, !film.isRecording, starting == nil else { return }
        for connection in [film.connection(with: .video), live.connection(with: .video)] {
            if let connection, connection.isVideoRotationAngleSupported(angle) { connection.videoRotationAngle = angle }
        }
    }

    /// Another lens of the same camera, also while it records. On the queue.
    private func zoomed(_ to: String) throws {
        guard let camera = input?.device, let lens = Self.sides.first(where: { $0.name == now.lens }).map({ Self.lenses($0.at) })?.first(where: { $0.name == to }) else {
            throw OwnCamera.Refused(why: "This camera has no such lens")
        }
        try camera.lockForConfiguration()
        camera.ramp(toVideoZoomFactor: min(lens.zoom, camera.maxAvailableVideoZoomFactor), withRate: 8)
        camera.unlockForConfiguration()
        now.zoom = to
    }

    // MARK: while it is open

    private func ready() {
        var n = now
        n.ready = session.isRunning && !session.isInterrupted && !over
        n.note = n.ready ? nil : n.note ?? "The camera is resting"
        now = n
    }

    private func watch() {
        let centre = NotificationCenter.default
        func on(_ name: Notification.Name, _ object: Any?, _ what: @escaping (Notification) -> Void) {
            watchers.append(centre.addObserver(forName: name, object: object, queue: nil) { [weak self] note in self?.queue.async { what(note) } })
        }
        on(AVCaptureSession.wasInterruptedNotification, session) { [weak self] note in
            guard let self else { return }
            let why = (note.userInfo?[AVCaptureSessionInterruptionReasonKey] as? Int).flatMap(AVCaptureSession.InterruptionReason.init)
            var n = self.now
            n.ready = false
            switch why {
            case .videoDeviceNotAvailableInBackground: n.note = "The camera rests while Studio isn't on the screen"
            case .videoDeviceInUseByAnotherClient: n.note = "Another app is using the camera"
            case .videoDeviceNotAvailableWithMultipleForegroundApps: n.note = "The camera only works while Studio has the whole screen"
            case .videoDeviceNotAvailableDueToSystemPressure: n.note = "The \(UIDevice.current.model) is too hot to film. Let it cool down"
            default: n.note = "The camera was interrupted"
            }
            self.now = n
        }
        on(AVCaptureSession.interruptionEndedNotification, session) { [weak self] _ in self?.ready() }
        on(AVCaptureSession.runtimeErrorNotification, session) { [weak self] _ in
            guard let self, !self.over else { return }
            if !self.session.isRunning { self.session.startRunning() }
            self.ready()
        }
        for name in [UIDevice.batteryLevelDidChangeNotification, UIDevice.batteryStateDidChangeNotification] { on(name, nil) { [weak self] _ in self?.battery() } }
    }

    private func battery() {
        DispatchQueue.main.async { [weak self] in
            let device = UIDevice.current
            device.isBatteryMonitoringEnabled = true
            let level = device.batteryLevel, plugged = device.batteryState != .unplugged
            self?.queue.async {
                guard let self, !self.over, level >= 0 else { return }
                var n = self.now
                (n.battery, n.charging) = (Int((level * 100).rounded()), plugged)
                self.now = n
            }
        }
    }

    func close() {
        try? record(false)
        queue.sync {
            over = true
            changed = { _ in }
            watching = nil
            watchers.forEach(NotificationCenter.default.removeObserver)
            session.stopRunning()
        }
        pictures.sync { live.setSampleBufferDelegate(nil, queue: nil) }
    }

    // MARK: the live picture

    private let drawing = CIContext(options: [.cacheIntermediates: false])
    private var due = 0.0

    func captureOutput(_ output: AVCaptureOutput, didOutput sample: CMSampleBuffer, from connection: AVCaptureConnection) {
        let n = now, want = n.picture, at = CMSampleBufferGetPresentationTimeStamp(sample).seconds
        // Making pictures warms the device. When it is hot they come more slowly, before the recording suffers
        let fps = ProcessInfo.processInfo.thermalState.rawValue >= ProcessInfo.ThermalState.serious.rawValue ? min(want.fps, 8) : want.fps
        guard at >= due - 0.005, let buffer = CMSampleBufferGetImageBuffer(sample) else { return }
        due = at - due > 1 / fps ? at + 1 / fps : due + 1 / fps
        let whole = CIImage(cvPixelBuffer: buffer), long = max(whole.extent.width, whole.extent.height)
        let scale = min(1, (want.half ? 640 : 1280) / long)
        let small = whole.transformed(by: CGAffineTransform(scaleX: scale, y: scale))
        let quality = CIImageRepresentationOption(rawValue: kCGImageDestinationLossyCompressionQuality as String)
        guard let jpeg = drawing.jpegRepresentation(of: small, colorSpace: CGColorSpace(name: CGColorSpace.sRGB)!, options: [quality: want.quality]) else { return }
        let (w, h) = (Int(small.extent.width), Int(small.extent.height))
        if n.width != w || n.height != h { queue.async { var n = self.now; (n.width, n.height) = (w, h); self.now = n } }
        pictured(jpeg)
    }

    // MARK: commands

    func set(_ key: String, _ value: String) throws -> String? {
        try queue.sync {
            let n = now
            if key == "preview_quality" {
                guard ["Full", "Balanced", "Light", "Minimal"].contains(value) else { throw OwnCamera.Refused(why: "\(value) isn't a preview quality") }
                now.preview = value
                return nil
            }
            if key == "lens_zoom", !n.zoomRests {
                try zoomed(value)
                keep("zoom.\(n.lens)", value)
                return nil
            }
            guard !n.recording, starting == nil else { throw OwnCamera.Refused(why: "Stop recording first") }
            guard input != nil else { throw OwnCamera.Refused(why: n.note ?? "The camera isn't open") }
            let note: String?
            switch key {
            case "lens": note = try choose(value, kept("zoom.\(value)", "1×"), n.resolution, n.rate); keep("lens", now.lens)
            case "lens_zoom": note = try choose(n.lens, value, n.resolution, n.rate); keep("zoom.\(n.lens)", now.zoom)
            case "resolution": note = try choose(n.lens, n.zoom, value, n.rate); keep("resolution", now.resolution)
            case "frame_rate": note = try choose(n.lens, n.zoom, n.resolution, value); keep("rate", now.rate)
            default: throw OwnCamera.Refused(why: "This camera has no such setting")
            }
            return note
        }
    }

    func record(_ on: Bool) throws {
        let done = DispatchSemaphore(value: 0)
        var problem: OwnCamera.Refused?
        let answer = { (why: OwnCamera.Refused?) in problem = why; done.signal() }
        queue.async { [self] in
            if on {
                if now.recording { return answer(nil) }
                guard now.ready, film.connection(with: .video) != nil else { return answer(OwnCamera.Refused(why: now.note ?? "The camera isn't open")) }
                turned()
                do {
                    let clip = try OwnCamera.newClip()
                    OwnCamera.filming = true
                    starting = answer
                    film.startRecording(to: clip, recordingDelegate: self)
                } catch { answer(OwnCamera.Refused(why: "There is nowhere to record: \(error.localizedDescription)")) }
            } else {
                guard film.isRecording || starting != nil else { return answer(nil) }
                stopping = answer
                film.stopRecording()
            }
        }
        guard done.wait(timeout: .now() + 15) == .success else {
            throw OwnCamera.Refused(why: on ? "The camera didn't start recording" : "The recording is still being saved")
        }
        if let problem { throw problem }
    }

    func fileOutput(_ output: AVCaptureFileOutput, didStartRecordingTo file: URL, from connections: [AVCaptureConnection]) {
        // Leaving the app ends the recording, and this is the time to finish the file in
        DispatchQueue.main.async { self.keepAlive = UIApplication.shared.beginBackgroundTask { self.rested() } }
        queue.async {
            self.now.recording = true
            self.starting?(nil)
            self.starting = nil
        }
    }

    func fileOutput(_ output: AVCaptureFileOutput, didFinishRecordingTo file: URL, from connections: [AVCaptureConnection], error: Error?) {
        // An error may only say why it ended: the file is still whole
        let whole = error == nil || (error as NSError?)?.userInfo[AVErrorRecordingSuccessfullyFinishedKey] as? Bool == true
        var problem = whole ? nil : OwnCamera.Refused(why: "The recording failed: \(error?.localizedDescription ?? "no reason given")")
        do { try OwnCamera.finished(file) } catch { problem = problem ?? OwnCamera.Refused(why: "The clip couldn't be kept: \(error.localizedDescription)") }
        OwnCamera.filming = false
        queue.async {
            self.now.recording = false
            self.starting?(problem ?? OwnCamera.Refused(why: "The recording stopped before it began"))
            self.stopping?(problem)
            (self.starting, self.stopping) = (nil, nil)
            self.turned()
        }
        DispatchQueue.main.async { self.rested() }
    }

    private func rested() {
        guard keepAlive != .invalid else { return }
        UIApplication.shared.endBackgroundTask(keepAlive)
        keepAlive = .invalid
    }
}

// MARK: - a pretend one, as the simulator has none

#if targetEnvironment(simulator)
private final class PretendCamera: Filming {
    var changed: (CameraNow) -> Void = { _ in }
    var pictured: (Data) -> Void = { _ in }
    static let there = ["Front": [], "Back": ["0.5×", "1×"]]
    private let queue = DispatchQueue(label: "pretend camera")
    private var timer: DispatchSourceTimer?
    private var now = CameraNow() { didSet { changed(now) } }
    private var writer: AVAssetWriter?, film: AVAssetWriterInput?, frames: AVAssetWriterInputPixelBufferAdaptor?
    private var count = 0, began = 0

    func open() {
        queue.sync {
            var n = now
            (n.lenses, n.resolutions, n.rates) = (["Front", "Back"], ["1080p", "720p"], ["25", "30"])
            (n.ready, n.note, n.width, n.height) = (true, nil, 640, 360)
            now = n
            let t = DispatchSource.makeTimerSource(queue: queue)
            t.schedule(deadline: .now(), repeating: .milliseconds(100))
            t.setEventHandler { [weak self] in self?.tick() }
            t.resume()
            timer = t
        }
    }

    private func tick() {
        count += 1
        let size = CGSize(width: 640, height: 360), form = UIGraphicsImageRendererFormat()
        form.scale = 1
        let picture = UIGraphicsImageRenderer(size: size, format: form).image { c in
            UIColor(hue: now.lens == "Front" ? 0.75 : 0.5, saturation: 0.5, brightness: 0.5, alpha: 1).setFill()
            c.fill(CGRect(origin: .zero, size: size))
            ("Pretend camera, \(now.lens.lowercased()) \(now.zooms.isEmpty ? "" : now.zoom)  \(count)" as NSString).draw(at: CGPoint(x: 30, y: 150), withAttributes: [.font: UIFont.boldSystemFont(ofSize: 34), .foregroundColor: UIColor.white])
        }
        if let jpeg = picture.jpegData(compressionQuality: 0.7) { pictured(jpeg) }
        guard let film, film.isReadyForMoreMediaData, let pool = frames?.pixelBufferPool, let drawn = CIImage(image: picture) else { return }
        var buffer: CVPixelBuffer?
        CVPixelBufferPoolCreatePixelBuffer(nil, pool, &buffer)
        guard let buffer else { return }
        CIContext().render(drawn, to: buffer)
        frames?.append(buffer, withPresentationTime: CMTime(value: CMTimeValue(count - began), timescale: 10))
    }

    func close() {
        try? record(false)
        queue.sync { timer?.cancel(); changed = { _ in } }
    }

    func record(_ on: Bool) throws {
        if on {
            try queue.sync {
                guard writer == nil else { return }
                let w = try AVAssetWriter(url: try OwnCamera.newClip(), fileType: .mov)
                let i = AVAssetWriterInput(mediaType: .video, outputSettings: [AVVideoCodecKey: AVVideoCodecType.h264, AVVideoWidthKey: 640, AVVideoHeightKey: 360])
                i.expectsMediaDataInRealTime = true
                frames = AVAssetWriterInputPixelBufferAdaptor(assetWriterInput: i, sourcePixelBufferAttributes: [kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA,
                    kCVPixelBufferWidthKey as String: 640, kCVPixelBufferHeightKey as String: 360])
                w.add(i)
                guard w.startWriting() else { throw OwnCamera.Refused(why: "The pretend camera couldn't film") }
                w.startSession(atSourceTime: .zero)
                (writer, film, began) = (w, i, count)
                OwnCamera.filming = true
                now.recording = true
            }
        } else {
            let done = DispatchSemaphore(value: 0)
            let w: AVAssetWriter? = queue.sync { film?.markAsFinished(); defer { (writer, film, frames) = (nil, nil, nil) }; return writer }
            guard let w else { return }
            w.finishWriting { done.signal() }
            done.wait()
            OwnCamera.filming = false
            try OwnCamera.finished(w.outputURL)
            queue.sync { now.recording = false }
        }
    }

    func set(_ key: String, _ value: String) throws -> String? {
        try queue.sync {
            guard !now.recording || ["preview_quality", "lens_zoom"].contains(key) else { throw OwnCamera.Refused(why: "Stop recording first") }
            switch key {
            case "lens":
                var n = now
                (n.lens, n.zoom, n.zooms, n.zoomRests) = (value, "1×", Self.there[value] ?? [], false)
                now = n
            case "lens_zoom":
                guard now.zooms.contains(value) else { throw OwnCamera.Refused(why: "This camera has no such lens") }
                now.zoom = value
            case "resolution": now.resolution = value
            case "frame_rate": now.rate = value
            case "preview_quality": now.preview = value
            default: throw OwnCamera.Refused(why: "This camera has no such setting")
            }
            return nil
        }
    }
}
#endif
