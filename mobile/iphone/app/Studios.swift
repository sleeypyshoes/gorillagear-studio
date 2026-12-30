import Foundation

/// Studios running on other machines: a Raspberry Pi, a computer, or another phone. Studios.kt is the same for Android.
enum Studios {
    static let port = 8070
    struct Found { let name: String, base: URL }

    /// What was typed, as Studio's address: it is the front door, whichever app's address it was. Nil when it is no address, or is
    /// plain http to somewhere on the internet.
    static func parse(_ text: String) -> URL? {
        let typed = text.trimmingCharacters(in: .whitespaces).lowercased()
        guard !typed.isEmpty, let u = URLComponents(string: typed.contains("://") ? typed : "x://" + typed), let host = u.host, !host.isEmpty else { return nil }
        let near = isNear(host)
        let scheme = u.scheme == "x" ? (near ? "http" : "https") : u.scheme
        guard scheme == "https" || scheme == "http" && near else { return nil }
        if host.allSatisfy({ $0.isNumber || $0 == "." }), ipv4(host) == nil { return nil }
        var out = URLComponents()
        out.scheme = scheme
        out.host = host
        out.port = scheme == "http" ? (u.port == nil || u.port == 8000 ? port : u.port) : u.port
        return out.url
    }

    /// A private address, a name only a home network knows, or Tailscale, which encrypts by itself.
    static func isNear(_ host: String) -> Bool {
        guard let ip = ipv4(host) else { return !host.contains(".") || [".local", ".lan", ".home", ".ts.net"].contains(where: host.hasSuffix) }
        return ip[0] == 10 || ip[0] == 172 && (16...31).contains(ip[1]) || ip[0] == 192 && ip[1] == 168 || ip[0] == 169 && ip[1] == 254
            || ip[0] == 100 && (64...127).contains(ip[1])
    }

    private static func ipv4(_ host: String) -> [Int]? {
        let parts = host.split(separator: ".", omittingEmptySubsequences: false).map { Int($0) ?? -1 }
        return parts.count == 4 && parts.allSatisfy((0...255).contains) ? parts : nil
    }

    private static let session: URLSession = {
        let c = URLSessionConfiguration.ephemeral
        c.timeoutIntervalForRequest = 4
        c.httpMaximumConnectionsPerHost = 2
        c.connectionProxyDictionary = [:]
        return URLSession(configuration: c)
    }()

    /// Sends something that needs no answer.
    static func send(_ ask: URLRequest) async { _ = try? await session.data(for: ask) }

    /// The Studio at an address, or nil.
    static func ask(_ base: URL) async -> Found? {
        guard let (data, _) = try? await session.data(from: base.appendingPathComponent("api/ping")),
              let said = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              said["app"] as? String == "gorillagear-studio" else { return nil }
        let name = String((said["machine"] as? String ?? "").prefix(40))
        return Found(name: name.isEmpty ? base.host ?? "" : name, base: base)
    }

    /// Studios joined before, the last one first.
    static var joined: [Found] {
        (UserDefaults.standard.array(forKey: "joined") as? [[String: String]] ?? []).compactMap { one in
            URL(string: one["at"] ?? "").map { Found(name: one["name"] ?? $0.host ?? "", base: $0) }
        }
    }

    /// A machine keeps its name when its address changes, so the name goes with its newest address.
    static func remember(_ one: Found) {
        let others = joined.filter { $0.base != one.base && $0.name != one.name }
        UserDefaults.standard.set(([one] + others).prefix(6).map { ["name": $0.name, "at": $0.base.absoluteString] }, forKey: "joined")
    }

    /// The front door of the machine a page is on: its address without the page.
    static func door(_ page: URL) -> URL? {
        guard page.scheme == "https" || page.scheme == "http", let host = page.host, isNear(host), !isSelf(host), var u = URLComponents(url: page, resolvingAgainstBaseURL: false) else { return nil }
        (u.path, u.query, u.fragment, u.user, u.password) = ("", nil, nil, nil, nil)
        return u.url
    }

    /// The Studio a page of another machine belongs to: at the page's own address, or beside it where the page is one of its apps', such as
    /// its cameras on port 8080. The app then stays the window for all of that machine.
    static func behind(_ page: URL) async -> Found? {
        guard let door = door(page) else { return nil }
        if let there = await ask(door) { return there }
        guard door.scheme == "http", door.port != port, var u = URLComponents(url: door, resolvingAgainstBaseURL: false) else { return nil }
        u.port = port
        guard let front = u.url else { return nil }
        return await ask(front)
    }

    static func isSelf(_ host: String) -> Bool { host == "localhost" || host.hasSuffix(".localhost") || host == "0.0.0.0" || host.hasPrefix("127.") || host.contains(":") }

    /// The Studios among this phone's neighbours on the Wi-Fi.
    static func find() async -> [Found] {
        var hosts: [String] = []
        for own in addresses() {
            let ip = own.split(separator: ".")
            hosts += (1...254).map { "\(ip[0]).\(ip[1]).\(ip[2]).\($0)" }.filter { $0 != own }
        }
        return await withTaskGroup(of: Found?.self) { group in
            var found: [Found] = [], next = 0
            func more() {
                guard next < hosts.count, let at = URL(string: "http://\(hosts[next]):\(port)") else { return }
                next += 1
                group.addTask { await ask(at) }
            }
            for _ in 0..<64 { more() }
            while let one = await group.next() {
                if let one { found.append(one) }
                more()
            }
            return found
        }
    }

    /// This phone's own addresses on Wi-Fi, never the mobile network's.
    private static func addresses() -> [String] {
        var list: UnsafeMutablePointer<ifaddrs>?, found: [String] = []
        guard getifaddrs(&list) == 0 else { return [] }
        defer { freeifaddrs(list) }
        var at = list
        while let i = at?.pointee {
            at = i.ifa_next
            guard let a = i.ifa_addr, a.pointee.sa_family == UInt8(AF_INET), String(cString: i.ifa_name).hasPrefix("en") else { continue }
            var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            if getnameinfo(a, socklen_t(a.pointee.sa_len), &host, socklen_t(host.count), nil, 0, NI_NUMERICHOST) == 0 {
                let ip = String(cString: host)
                if isNear(ip) { found.append(ip) }
            }
        }
        return found
    }
}
