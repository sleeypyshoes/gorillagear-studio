import AVFoundation
import UIKit

/// Studio and its apps, running in this app. They start once, and end with it: Python, Node and Go can't be started twice.
enum OnThisPhone {
    static let address = URL(string: "http://127.0.0.1:8070")!
    private static var started = false
    /// Studio's own folder, once it has started.
    private(set) static var folder: URL?

    /// What the app's own programs and pages show each other. Every app on the phone can reach the addresses they answer on, and
    /// without the key they answer nobody there. See internal/suite/door.go.
    static let key: String = {
        var bytes = [UInt8](repeating: 0, count: 32)
        guard SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess else { fatalError("no randomness") }
        return bytes.map { String(format: "%02x", $0) }.joined()
    }()

    @MainActor static func start() throws {
        if started { return }
        let files = FileManager.default
        let code = Bundle.main.resourceURL!.appendingPathComponent("code")
        let own = try files.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        let home = own.appendingPathComponent("home"), studio = home.appendingPathComponent(".local/share/gorillagear/studio"),       // as suite.DefaultDir has it
            parts = own.appendingPathComponent("parts")
        // The shoots are in Documents, so that they can be seen in the Files app
        let shoots = try files.url(for: .documentDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        try files.createDirectory(at: shoots.appendingPathComponent("Shoots"), withIntermediateDirectories: true)
        try files.createDirectory(at: home, withIntermediateDirectories: true)
        // Made again each time: an update can move the app's folders
        let videos = home.appendingPathComponent("Videos")
        try? files.removeItem(at: videos)
        try files.createSymbolicLink(at: videos, withDestinationURL: shoots)

        // What PiPrompter records too. Its settings and scripts stay where nobody deletes them by mistake
        let takes = home.appendingPathComponent("PiPrompter/takes"), seen = shoots.appendingPathComponent("PiPrompter")
        if (try? files.destinationOfSymbolicLink(atPath: takes.path)) != nil { try files.removeItem(at: takes) }
        else if files.fileExists(atPath: takes.path), !files.fileExists(atPath: seen.path) { try files.moveItem(at: takes, to: seen) }      // from before 27 December 2026
        if !files.fileExists(atPath: takes.path) {
            try files.createDirectory(at: seen, withIntermediateDirectories: true)
            try files.createDirectory(at: takes.deletingLastPathComponent(), withIntermediateDirectories: true)
            try files.createSymbolicLink(at: takes, withDestinationURL: seen)
        }

        // What this device's own camera records, until PiPrompter puts it with its session
        let clips = shoots.appendingPathComponent("Camera")

        // The notes Studio goes by. All of them run already, so there is nothing for it to start
        for from in ["piprompter/autocue", "multicam/multicam", "anysync"] {
            let data = try Data(contentsOf: code.appendingPathComponent(from + "/suite-app.json"))
            guard var note = try JSONSerialization.jsonObject(with: data) as? [String: Any], let id = note["id"] as? String else { continue }
            note["runs_on"] = ["iphone"]
            note["launch"] = [String]()
            note["installed_at"] = ISO8601DateFormatter().string(from: Date())
            for folder in [studio.appendingPathComponent("apps"), parts] {
                try files.createDirectory(at: folder, withIntermediateDirectories: true)
                try JSONSerialization.data(withJSONObject: note).write(to: folder.appendingPathComponent(id + ".json"), options: .atomic)
            }
        }

        let surroundings = [
            "HOME": home.path,
            "LANG": "en_GB.UTF-8",
            "GORILLAGEAR_STUDIO_DIR": studio.path,
            "GORILLAGEAR_PARTS": parts.path,
            "GORILLAGEAR_DOOR_KEY": key,
            "GORILLAGEAR_SOUND": "program",
            "GORILLAGEAR_ONE_PROGRAM": "1",
            "GORILLAGEAR_DEVICE": UIDevice.current.model,
            "GORILLAGEAR_OWN_CAMERA": "127.0.0.1:8090",
            "GORILLAGEAR_OWN_CLIPS": clips.path,
            "GORILLAGEAR_OWN_LENSES": OwnCamera.there,
            "GORILLAGEAR_VOSK": "",
            "GORILLAGEAR_VIDEO": Bundle.main.privateFrameworksPath! + "/StudioVideo.framework/StudioVideo",
            "AUTOCUE_MODELS": code.appendingPathComponent("models").path,
            "PIPROMPTER_HOME": home.appendingPathComponent("PiPrompter").path,
        ]
        for (name, value) in surroundings { setenv(name, value, 1) }
        started = true
        folder = studio
        AnswerSound { SoundDoor.answer($0) }
        OwnCamera.clips = clips
        AnswerCamera { OwnCamera.answer($0) }
        StartStudio(surroundings.map { "\($0)=\($1)" }, ["studio", "-service", "-installed", "-kind", "iphone", "-machine", UIDevice.current.model.lowercased()])
        // The microphone first: PiPrompter opens it as it starts, and answers nobody while the question is on the screen
        let python = Bundle.main.resourceURL!.appendingPathComponent("python").path, words = ["python3", code.appendingPathComponent("all_in_one.py").path, code.path]
        AVAudioApplication.requestRecordPermission { _ in StartPython(python, words) }
        // "--jitless" is all a real iPhone allows. Said here so that the simulator is the same
        StartNode(["node", "--jitless", "--require", code.appendingPathComponent("node_here.js").path, code.appendingPathComponent("anysync/src/cli.js").path, "--no-window"])
    }
}
