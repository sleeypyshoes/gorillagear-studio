import UIKit

/// This device's battery, and whether it is too hot, for Studio: Home shows it, and warns before a take. The web pages can't ask an iPad.
@MainActor enum Condition {
    private static func read() -> [String: Any] {
        let device = UIDevice.current
        device.isBatteryMonitoringEnabled = true
        var now: [String: Any] = ["hot": [.serious, .critical].contains(ProcessInfo.processInfo.thermalState)]
        if device.batteryLevel >= 0, device.batteryState != .unknown {
            now["battery"] = Int((device.batteryLevel * 100).rounded())
            now["charging"] = device.batteryState != .unplugged
        }
        return now
    }

    /// For the Studio that runs here, which reads it from its own folder (internal/suite/condition.go).
    static func keep(_ folder: URL) {
        try? JSONSerialization.data(withJSONObject: read()).write(to: folder.appendingPathComponent("condition.json"), options: .atomic)
    }

    /// For a Studio on another machine that this app has joined. It knows this device by its cookie, or by its id where there is no PIN.
    static func tell(_ base: URL, cookies: [HTTPCookie], id: String) async {
        var said = read()
        said["id"] = id
        var ask = URLRequest(url: base.appendingPathComponent("api/condition"))
        ask.httpMethod = "POST"
        ask.httpShouldHandleCookies = false
        ask.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if !cookies.isEmpty { ask.setValue(HTTPCookie.requestHeaderFields(with: cookies)["Cookie"], forHTTPHeaderField: "Cookie") }
        ask.httpBody = try? JSONSerialization.data(withJSONObject: said)
        await Studios.send(ask)
    }
}
