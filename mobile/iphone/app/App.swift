import UIKit
import WebKit

@main
final class App: UIResponder, UIApplicationDelegate {
    var window: UIWindow?

    func application(_ app: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        setvbuf(stdout, nil, _IONBF, 0)
        app.isIdleTimerDisabled = true          // someone may be reading from it
        let window = UIWindow(frame: UIScreen.main.bounds)
        window.overrideUserInterfaceStyle = .dark
        window.rootViewController = Screen()
        window.makeKeyAndVisible()
        self.window = window
        return true
    }

    /// Hold the app's icon, "Choose again".
    func application(_ app: UIApplication, performActionFor item: UIApplicationShortcutItem, completionHandler done: @escaping (Bool) -> Void) {
        (window?.rootViewController as? Screen)?.offer()
        done(true)
    }
}

/// Studio's own pages, full screen: served by this phone to itself, or by a Raspberry Pi or computer it has joined. Which one is
/// asked the first time. MainActivity.kt is the same for Android.
final class Screen: UIViewController, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate, UITextFieldDelegate {
    private enum Look {     // gorilla-gear-theme 1.1.0, Midnight
        static let bg = UIColor(red: 0x0C / 255, green: 0x0B / 255, blue: 0x14 / 255, alpha: 1)
        static let raised = UIColor(red: 0x22 / 255, green: 0x1F / 255, blue: 0x33 / 255, alpha: 1)
        static let text = UIColor(red: 0xF3 / 255, green: 0xF1 / 255, blue: 0xFF / 255, alpha: 1)
        static let muted = UIColor(red: 0xA9 / 255, green: 0xA6 / 255, blue: 0xC4 / 255, alpha: 1)
        static let accent = UIColor(red: 0x54 / 255, green: 0x42 / 255, blue: 0xD6 / 255, alpha: 1)
    }

    private let stack = UIStackView()
    private var page: WKWebView!
    private var showing: URL?           // the Studio whose pages these are
    private var search: Task<Void, Never>?
    private var called = (by: URL?.none, id: "")      // what Studio's own page calls this device, where there is no PIN and so no cookie to know it by
    private let field = UITextField()

    override var prefersStatusBarHidden: Bool { true }
    override var prefersHomeIndicatorAutoHidden: Bool { true }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Look.bg
        let c = WKWebViewConfiguration()
        c.allowsInlineMediaPlayback = true
        c.mediaTypesRequiringUserActionForPlayback = []
        c.preferences.javaScriptCanOpenWindowsAutomatically = true      // the pages are our own, and "a window" is another app
        c.preferences.isElementFullscreenEnabled = true
        // Switch: the pages may ask for this device's own Studio or the list (gorillagear:), and link to other Studios plainly
        c.applicationNameForUserAgent = "GorillaGearStudio/0.1.0 GorillaGearSwitch/1 (\(UIDevice.current.model))"
        page = WKWebView(frame: .zero, configuration: c)
        page.navigationDelegate = self
        page.uiDelegate = self
        page.allowsBackForwardNavigationGestures = true
        page.isOpaque = false
        page.backgroundColor = Look.bg
        page.scrollView.contentInsetAdjustmentBehavior = .never
        page.isHidden = true
        stack.axis = .vertical
        stack.spacing = 10
        for v in [page!, stack] {
            v.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(v)
        }
        let safe = view.safeAreaLayoutGuide
        let wide = stack.widthAnchor.constraint(equalTo: safe.widthAnchor, constant: -56)
        wide.priority = .defaultHigh
        NSLayoutConstraint.activate([
            page.topAnchor.constraint(equalTo: safe.topAnchor), page.bottomAnchor.constraint(equalTo: safe.bottomAnchor),
            page.leadingAnchor.constraint(equalTo: safe.leadingAnchor), page.trailingAnchor.constraint(equalTo: safe.trailingAnchor),
            stack.centerXAnchor.constraint(equalTo: safe.centerXAnchor), stack.bottomAnchor.constraint(lessThanOrEqualTo: view.keyboardLayoutGuide.topAnchor, constant: -12),
            wide, stack.widthAnchor.constraint(lessThanOrEqualToConstant: 420),
        ])
        let middle = stack.centerYAnchor.constraint(equalTo: safe.centerYAnchor)
        middle.priority = .defaultHigh
        middle.isActive = true

        let last = ProcessInfo.processInfo.environment["GORILLAGEAR_WHERE"] ?? UserDefaults.standard.string(forKey: "where") ?? ""
        if last == "here" { here() } else if let at = URL(string: last), at.host != nil {
            join(Studios.joined.first { $0.base == at } ?? .init(name: at.host ?? "", base: at))
        } else { offer() }

        Task { [weak self] in
            while let self {
                await self.sayHow()
                try? await Task.sleep(nanoseconds: 30_000_000_000)
            }
        }
    }

    /// Tells Studio how this device is, twice a minute: the one here by a file, and one it has joined whichever of its pages is open.
    private func sayHow() async {
        guard let to = showing else { return }
        if to == OnThisPhone.address {
            if let folder = OnThisPhone.folder { Condition.keep(folder) }
            return
        }
        guard let host = to.host, !page.isHidden else { return }
        if let at = page.url, at.host == host, at.port == to.port, let id = try? await page.evaluateJavaScript("localStorage.getItem('deviceId') || ''") as? String { called = (to, id) }
        let cookies = await page.configuration.websiteDataStore.httpCookieStore.allCookies().filter { $0.domain == host }
        if showing == to { await Condition.tell(to, cookies: cookies, id: called.by == to ? called.id : "") }
    }

    // MARK: the first screen

    private func fill(_ views: [UIView]) {
        search?.cancel()
        stack.arrangedSubviews.forEach { $0.removeFromSuperview() }
        let title = label("GORILLAGEAR Studio", 26, Look.text, .bold)
        stack.addArrangedSubview(title)
        stack.setCustomSpacing(28, after: title)
        views.forEach(stack.addArrangedSubview)
        stack.isHidden = false
        page.isHidden = true
    }

    private func label(_ text: String, _ size: CGFloat, _ colour: UIColor, _ weight: UIFont.Weight = .regular) -> UILabel {
        let l = UILabel()
        l.text = text
        l.textColor = colour
        l.font = UIFontMetrics.default.scaledFont(for: .systemFont(ofSize: size, weight: weight), maximumPointSize: size * 1.5)
        l.adjustsFontForContentSizeCategory = true
        l.numberOfLines = 0
        l.textAlignment = .center
        l.preferredMaxLayoutWidth = min(UIScreen.main.bounds.width - 56, 420)
        l.setContentCompressionResistancePriority(.required, for: .vertical)
        return l
    }

    private func button(_ text: String, main: Bool = false, _ act: @escaping () -> Void) -> UIButton {
        var c = UIButton.Configuration.filled()
        c.title = text
        c.baseBackgroundColor = main ? Look.accent : Look.raised
        c.baseForegroundColor = main ? .white : Look.text
        c.cornerStyle = .medium
        c.contentInsets = .init(top: 14, leading: 16, bottom: 14, trailing: 16)
        return UIButton(configuration: c, primaryAction: UIAction { _ in act() })
    }

    func offer() {
        showing = nil
        page.stopLoading()
        let known = Studios.joined.prefix(4).map { one in button("\(one.name)  \(one.base.host ?? "")") { [weak self] in self?.join(one) } }
        fill([
            button("Run Studio on this \(UIDevice.current.model)", main: true) { [weak self] in self?.here() },
            label("Nothing else needed. Your scripts and shoots stay on it.", 14, Look.muted),
        ] + known + [
            button(known.isEmpty ? "Join a Raspberry Pi or computer" : "Look for another") { [weak self] in self?.look() },
            label("Use this \(UIDevice.current.model) with a Studio that is already running.", 14, Look.muted),
        ])
    }

    private func look() {
        let say = label("Looking on this Wi-Fi…", 15, Look.muted)
        field.attributedPlaceholder = NSAttributedString(string: "Address, like 192.168.0.10", attributes: [.foregroundColor: Look.muted])
        field.textColor = Look.text
        field.borderStyle = .roundedRect
        field.backgroundColor = Look.raised
        field.keyboardType = .URL
        field.returnKeyType = .go
        field.autocapitalizationType = .none
        field.autocorrectionType = .no
        field.delegate = self
        let found = UIStackView()
        found.axis = .vertical
        found.spacing = 10
        fill([found, field, button("Join") { [weak self] in self?.typed(say) }, say, button("Back") { [weak self] in self?.offer() }])
        search = Task { [weak self] in
            // The first search ever is refused while the iPad still asks whether Studio may use the local network, and nothing says when it was allowed
            var all = await Studios.find()
            for _ in 0..<4 where all.isEmpty && !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 3_000_000_000)
                all = await Studios.find()
            }
            guard let self, !Task.isCancelled else { return }
            say.text = all.isEmpty ? "None found. Check that both are on the same Wi-Fi and that Studio may use your local network (Settings, Apps), or type the address."
                : "Pick one, or type an address."
            for one in all { found.addArrangedSubview(self.button("\(one.name)  \(one.base.host ?? "")", main: true) { [weak self] in self?.join(one) }) }
        }
    }

    func textFieldShouldReturn(_ field: UITextField) -> Bool {
        if let say = stack.arrangedSubviews.compactMap({ $0 as? UILabel }).last { typed(say) }
        return true
    }

    private func typed(_ say: UILabel) {
        field.resignFirstResponder()
        guard let at = Studios.parse(field.text ?? "") else { say.text = "That isn't an address on your Wi-Fi."; return }
        search?.cancel()
        say.text = "Asking \(at.host ?? "")…"
        search = Task { [weak self] in
            let there = await Studios.ask(at)
            guard let self, !Task.isCancelled else { return }
            if let there { self.join(there) } else { say.text = "Studio didn't answer at \(at.host ?? "")." }
        }
    }

    private func waiting(_ text: String) {
        let wheel = UIActivityIndicatorView(style: .large)
        wheel.color = Look.muted
        wheel.startAnimating()
        fill([wheel, label(text, 15, Look.muted), button("Choose again") { [weak self] in self?.offer() }])
    }

    // MARK: Studio's pages

    private func here() {
        UserDefaults.standard.set("here", forKey: "where")
        showing = OnThisPhone.address
        waiting("Starting Studio…")
        do { try OnThisPhone.start() } catch {
            fill([label("Studio didn't start: \(error.localizedDescription)", 15, Look.muted), button("Choose again") { [weak self] in self?.offer() }])
            return
        }
        search = Task { [weak self] in
            while !Task.isCancelled, await Studios.ask(OnThisPhone.address) == nil { try? await Task.sleep(nanoseconds: 300_000_000) }
            guard let self, !Task.isCancelled else { return }
            // The pages show the key as our programs do. Strict: only our own pages send it
            for host in ["127.0.0.1", "localhost"] {
                if let c = HTTPCookie(properties: [.name: "gg_door", .value: OnThisPhone.key, .domain: host, .path: "/", .sameSitePolicy: "strict",
                                                   HTTPCookiePropertyKey("HttpOnly"): "TRUE"]) {
                    await self.page.configuration.websiteDataStore.httpCookieStore.setCookie(c)
                }
            }
            self.page.load(URLRequest(url: OnThisPhone.address))
        }
    }

    /// Goes over to the Studio on another machine: to its front page, or the page of it that was asked for.
    private func join(_ to: Studios.Found, page asked: URL? = nil) {
        UserDefaults.standard.set(to.base.absoluteString, forKey: "where")
        showing = to.base
        waiting("Waiting for \(to.name). Is it on, and on this Wi-Fi?")
        page.load(URLRequest(url: asked ?? to.base))
        search = Task { [weak self] in
            while !Task.isCancelled {
                if let there = await Studios.ask(to.base) {
                    if !Task.isCancelled { Studios.remember(there) }
                    return
                }
                // Its address may have changed. The same machine by its name, then
                let moved = await Studios.find().first { $0.name == to.name }
                guard let self, !Task.isCancelled else { return }
                if let moved { return self.join(moved) }
                try? await Task.sleep(nanoseconds: 5_000_000_000)
            }
        }
    }

    /// A page links to another machine. If a Studio answers there, this app goes to it; anything else is for the browser.
    private func follow(_ url: URL) {
        guard Studios.door(url) != nil else { return hand(url) }
        let from = showing
        Task { [weak self] in
            let there = await Studios.behind(url)
            guard let self, self.showing == from else { return }
            if let there { self.join(there, page: url) } else { self.hand(url) }
        }
    }

    private func ours(_ url: URL) -> Bool {
        guard let host = url.host else { return url.absoluteString.hasPrefix("about:") }
        return host == showing?.host || showing == OnThisPhone.address && host == "localhost"
    }

    func webView(_ v: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler decide: @escaping (WKNavigationActionPolicy) -> Void) {
        if action.shouldPerformDownload { return decide(.download) }
        if let url = action.request.url, url.scheme == "gorillagear" {
            decide(.cancel)
            switch url.host {
            case "here": here()
            case "studios": offer()
            default: break
            }
            return
        }
        // Another machine's pages have no business with the Studio on this one
        if let host = action.request.url?.host, Studios.isSelf(host), !Studios.isSelf(showing?.host ?? "") { return decide(.cancel) }
        guard let url = action.request.url, url.scheme == Self.files || action.targetFrame?.isMainFrame ?? true, !ours(url) else {
            if action.targetFrame?.isMainFrame ?? false {
                going = action.request.url
                log("ASKED \(Date().formatted(.iso8601)) for \(going?.absoluteString ?? "") at \(v.url?.absoluteString ?? "nowhere"), sent by \(action.request.value(forHTTPHeaderField: "Referer") ?? "nobody"), kind \(action.navigationType.rawValue)")
            }
            return decide(.allow)
        }
        follow(url)
        decide(.cancel)
    }

    /// The page on its way in, until it is there: the one to try again when something goes wrong in between.
    private var going: URL?

    /// Said in the simulator's log, for try_it.sh.
    private func log(_ text: @autoclosure () -> String) {
        #if targetEnvironment(simulator)
        print(text())
        #endif
    }

    /// How a page asks for a folder to be shown: the Files app opens at this address.
    private static let files = "shareddocuments"

    private var handed = 0          // how many addresses went to another app: the tour waits for its own

    /// What isn't one of Studio's pages goes to the app that opens it.
    private func hand(_ url: URL) {
        guard ["https", "http", Self.files].contains(url.scheme) else { return }
        log("HANDING \(url.scheme ?? "")")
        UIApplication.shared.open(url) { [weak self] done in
            print("HANDED \(url.scheme ?? "") \(done ? "ok" : "refused")")
            self?.handed += 1
            if !done { self?.tell(url.scheme == Self.files ? "The Files app couldn't show that folder." : "That address couldn't be opened.") }
        }
    }

    private func tell(_ text: String) {
        let box = UIAlertController(title: nil, message: text, preferredStyle: .alert)
        box.addAction(UIAlertAction(title: "OK", style: .default))
        present(box, animated: true)
    }

    // MARK: files the pages give

    func webView(_ v: WKWebView, decidePolicyFor response: WKNavigationResponse, decisionHandler decide: @escaping (WKNavigationResponsePolicy) -> Void) {
        let said = (response.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Content-Disposition") ?? ""
        let isFile = said.lowercased().hasPrefix("attachment") || !response.canShowMIMEType
        if isFile { going = nil }
        decide(isFile ? .download : .allow)
    }

    func webView(_ v: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) { download.delegate = self }
    func webView(_ v: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) { download.delegate = self }

    private var arriving: [WKDownload: URL] = [:]

    func download(_ download: WKDownload, decideDestinationUsing response: URLResponse, suggestedFilename name: String, completionHandler done: @escaping (URL?) -> Void) {
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let to = folder.appendingPathComponent((name as NSString).lastPathComponent)
        arriving[download] = to
        done(to)
    }

    /// Where it goes is asked the way every app does: Files, AirDrop, another app.
    func downloadDidFinish(_ download: WKDownload) {
        guard let file = arriving.removeValue(forKey: download) else { return }
        let share = UIActivityViewController(activityItems: [file], applicationActivities: nil)
        share.completionWithItemsHandler = { _, _, _, _ in try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
        share.popoverPresentationController?.sourceView = view          // an iPad needs to know where to point
        share.popoverPresentationController?.sourceRect = CGRect(x: view.bounds.midX, y: view.bounds.maxY - 60, width: 1, height: 1)
        present(share, animated: true)
    }

    func download(_ download: WKDownload, didFailWithError error: Error, resumeData: Data?) {
        if let file = arriving.removeValue(forKey: download) { try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
        tell("That file couldn't be saved: \(error.localizedDescription)")
    }

    /// The call screen of an interview uses the camera and the microphone. iOS itself has asked the person by then.
    func webView(_ v: WKWebView, requestMediaCapturePermissionFor origin: WKSecurityOrigin, initiatedByFrame f: WKFrameInfo, type: WKMediaCaptureType,
                 decisionHandler decide: @escaping (WKPermissionDecision) -> Void) {
        decide(URL(string: "http://\(origin.host)").map(ours) == true ? .grant : .deny)
    }

    /// A link that asks for a new window opens in this one, or in the app it is for. An empty window is no use to anyone.
    func webView(_ v: WKWebView, createWebViewWith c: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if action.targetFrame == nil, let url = action.request.url, url.scheme != "about", !url.absoluteString.isEmpty { if ours(url) || url.scheme == "gorillagear" { v.load(action.request) } else { follow(url) } }
        return nil
    }

    func webView(_ v: WKWebView, didCommit navigation: WKNavigation!) {
        log("WENT \(v.url?.host ?? "")\(v.url?.path ?? "")")
        going = nil
        guard showing != nil else { return }
        page.isHidden = false
        stack.isHidden = true
    }

    #if targetEnvironment(simulator)
    /// For try_it.sh, which has no fingers: each section in turn, long enough for a picture.
    func webView(_ v: WKWebView, didFinish navigation: WKNavigation!) {
        guard !touring, let tour = ProcessInfo.processInfo.environment["GORILLAGEAR_TOUR"] else { return }
        touring = true
        Task {
            try? await Task.sleep(nanoseconds: 3_000_000_000)
            var before = ""
            for name in ["Skip"] + tour.split(separator: ",").map(String.init) {
                // On a phone, Sync is under More
                let pressed = try? await v.evaluateJavaScript("(() => { const find = () => [...document.querySelectorAll('button, a')].find((e) => e.textContent.trim() === '\(name)' && e.offsetParent); if (!find() && '\(name)' !== 'Skip') document.querySelector('[data-do=more]')?.click(); const b = find(); if (b) b.click(); return !!b; })()")
                // A section that opened has the app's own page in a frame. One that didn't says why, and has none
                var shown = "", seconds = 0
                while seconds < (name == "Skip" ? 1 : 60), shown.isEmpty || shown == before {
                    try? await Task.sleep(nanoseconds: 1_000_000_000)
                    seconds += 1
                    shown = (try? await v.evaluateJavaScript("([...document.querySelectorAll('iframe')].find((f) => !f.hidden && f.src) || {}).src || ''") as? String) ?? ""
                }
                if name == "Skip" { continue }
                try? await Task.sleep(nanoseconds: 8_000_000_000)        // for its page to fill
                print("TOUR \(name) \(pressed as? Bool == true && !shown.isEmpty && shown != before ? "ok" : "didn't open") \(shown) after \(seconds) s")
                before = shown
                try? await Task.sleep(nanoseconds: 6_000_000_000)
            }
            if UIDevice.current.userInterfaceIdiom == .pad { await windows(v) }
        }
    }

    private var touring = false

    /// What would open a window or another program on a computer, each by its own button.
    private func windows(_ v: WKWebView) async {
        func wait(_ what: String, _ js: String) async -> Bool {
            for _ in 0 ..< 60 {
                if (try? await v.evaluateJavaScript("!!(\(js))")) as? Bool == true { print("TOUR \(what) ok"); return true }
                try? await Task.sleep(nanoseconds: 500_000_000)
            }
            let said = (try? await v.evaluateJavaScript("location.href + ' ' + document.body.innerText.slice(0, 400)")) as? String ?? ""
            print("TOUR \(what) didn't open \(said.replacingOccurrences(of: "\n", with: " / "))")
            return false
        }
        func press(_ selector: String) async -> Bool { await wait("press \(selector)", "(() => { const b = document.querySelector('\(selector)'); if (b && !b.disabled) b.click(); return b && !b.disabled; })()") }
        func pause(_ seconds: UInt64) async { try? await Task.sleep(nanoseconds: seconds * 1_000_000_000) }

        _ = await press(".nav [data-to=prompter]")
        _ = await press("[data-do=script]")
        _ = await wait("Script", "location.port === '8000' && window === top && document.getElementById('studio-home') && !document.getElementById('studio-home').hidden")
        await pause(6)
        _ = await press("#studio-home")
        _ = await wait("Home", "location.port === '8070' && document.querySelector('.nav')")
        _ = try? await v.callAsyncJavaScript("await fetch('/api/interview/invite', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: 'Try', host: 'Sam', questions: ['One?', 'Two?'] }) })", contentWorld: .page)
        _ = try? await v.evaluateJavaScript("window.before = true")        // a slow load would take the next page's place
        v.load(URLRequest(url: OnThisPhone.address))
        _ = await wait("A fresh page", "!window.before && document.querySelector('.nav')")
        await pause(3)
        _ = await wait("Interview page", "(() => { const b = document.querySelector('[data-to=podcast]'); if (b) b.click(); else document.querySelector('[data-do=more]')?.click(); return document.querySelector('[data-do=ivscreen]'); })()")
        _ = await press("[data-do=ivscreen]")
        _ = await wait("Interview", "location.pathname === '/interview.html' && document.getElementById('go') && !document.getElementById('go').disabled")
        await pause(6)
        // As the call would: a recording made here, by this phone's own microphone
        let made = try? await v.callAsyncJavaScript("""
            const s = await navigator.mediaDevices.getUserMedia({ audio: true }), r = new MediaRecorder(s, { mimeType: 'audio/mp4;codecs=mp4a.40.2' }), all = [];
            r.ondataavailable = (e) => all.push(e.data.size);
            const size = () => all.reduce((a, b) => a + b, 0), began = Date.now();
            r.start(500);
            do await new Promise((ok) => setTimeout(ok, 3000)); while (size() <= 2000 && Date.now() - began < 30000);     // a busy Mac gave no sound at all in the first three seconds (28 December)
            r.stop(); await new Promise((ok) => { r.onstop = ok; });
            s.getTracks().forEach((t) => t.stop());
            return [size(), Date.now() - began];
            """, contentWorld: .page)
        let sound = made as? [Int] ?? [0, 0]
        print("TOUR Recording \(sound[0] > 2000 ? "ok" : "didn't open") \(sound[0]) bytes in \(sound[1]) ms")
        _ = await press("#go")
        await pause(5)
        _ = await press("#bar [data-do=leave]")
        _ = await wait("Back", "document.querySelector('.nav') && location.pathname === '/'")
        // What is printed reaches try_it.sh up to a minute late, so it is told with a file, and takes that away when it is done
        func leave(_ name: String, _ text: String) async {
            let file = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0].appendingPathComponent(name)
            try? text.write(to: file, atomically: true, encoding: .utf8)
            for _ in 0 ..< 180 where FileManager.default.fileExists(atPath: file.path) { await pause(1) }
        }
        // Another machine asks for this iPad's camera. What it would send comes from the page itself: only the way in from outside is left out
        let lend = "const lend = async (at, body) => (await fetch('/api/lend/' + at, { method: body ? 'POST' : 'GET', headers: { 'Content-Type': 'application/json', 'X-Studio-Name': 'Desktop' }, body: body && JSON.stringify(body) }));"
        func said(_ js: String) async -> String {
            do { return try await v.callAsyncJavaScript(lend + js, contentWorld: .page) as? String ?? "nothing" } catch { return "\(error)" }
        }
        let offers = await said("window.offered = (await (await lend('cameras')).json()).cameras; return JSON.stringify(window.offered);")
        print("TOUR offers \(offers)")
        let asks = await said("window.asking = () => lend('take', { camera: window.offered[0].id, ask: true, first: true }); const r = await window.asking(); window.again = setInterval(window.asking, 3000); return r.status + ' ' + await r.text();")
        print("TOUR asks \(asks)")
        _ = await wait("Asked for its camera", "document.querySelector('.lent-ask h2')?.innerText === 'Let Desktop use this iPad’s cameras?'")
        await leave("tour-asked", "")
        _ = await press(".lent-ask button.p")
        _ = await wait("Question gone", "!document.querySelector('.lent-ask')")
        // A page can't read a moving picture as another machine does, so try_it.sh does that. It needs the key, as our own programs do
        let lent = await said("const t = await (await window.asking()).json(); return t.ok ? t.id : JSON.stringify(t);")
        print("TOUR lent \(lent)")
        await leave("tour-lent", "\(OnThisPhone.key) \(lent)")
        _ = try? await v.evaluateJavaScript("clearInterval(window.again)")
        let before = handed
        _ = await press("[data-do=shoot][data-what=folder]")       // HANDED says how that went
        for _ in 0..<90 where handed == before { await pause(1) }   // a busy Mac took longer than three seconds (28 December), then than thirty (29 December)
        if handed == before { print("TOUR the page says \((try? await v.evaluateJavaScript("document.querySelector('.notes')?.innerText || 'nothing'")) as? String ?? "")") }
        await pause(3)
        _ = await press(".switch a[href=\"gorillagear://studios\"]")        // the way over to the Pi, from this iPad's own Home
        await pause(2)
        print("TOUR List \(page.isHidden && !stack.isHidden ? "ok" : "didn't open")")
        await pause(4)
        here()
        _ = await wait("This iPad again", "document.querySelector('.nav')")
        print("TOUR over")
    }
    #endif

    /// One of the apps is still starting, or the Pi is off or out of reach.
    func webView(_ v: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        guard let at = showing, (error as NSError).domain == NSURLErrorDomain, (error as NSError).code != NSURLErrorCancelled else { return }     // WebKit's own: it became a file, or went elsewhere
        let again = (error as NSError).userInfo[NSURLErrorFailingURLErrorKey] as? URL ?? going ?? at
        log("FAILED \((error as NSError).code) on the way to \(again.path)")
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in
            guard let self, self.showing == at else { return }
            self.page.load(URLRequest(url: again))
        }
    }

    /// iOS took the page's memory back. On the way to another page, that one is what is wanted.
    func webViewWebContentProcessDidTerminate(_ v: WKWebView) {
        log("ENDED by iOS at \(v.url?.path ?? ""), on the way to \(going?.path ?? "nowhere")")
        if let going, showing != nil { v.load(URLRequest(url: going)) } else { v.reload() }
    }

    // The pages' own questions, which WebKit leaves to the app
    func webView(_ v: WKWebView, runJavaScriptAlertPanelWithMessage text: String, initiatedByFrame f: WKFrameInfo, completionHandler done: @escaping () -> Void) {
        let box = UIAlertController(title: nil, message: text, preferredStyle: .alert)
        box.addAction(UIAlertAction(title: "OK", style: .default) { _ in done() })
        present(box, animated: true)
    }

    func webView(_ v: WKWebView, runJavaScriptConfirmPanelWithMessage text: String, initiatedByFrame f: WKFrameInfo, completionHandler done: @escaping (Bool) -> Void) {
        let box = UIAlertController(title: nil, message: text, preferredStyle: .alert)
        box.addAction(UIAlertAction(title: "Cancel", style: .cancel) { _ in done(false) })
        box.addAction(UIAlertAction(title: "OK", style: .default) { _ in done(true) })
        present(box, animated: true)
    }

    func webView(_ v: WKWebView, runJavaScriptTextInputPanelWithPrompt text: String, defaultText: String?, initiatedByFrame f: WKFrameInfo, completionHandler done: @escaping (String?) -> Void) {
        let box = UIAlertController(title: nil, message: text, preferredStyle: .alert)
        box.addTextField { $0.text = defaultText }
        box.addAction(UIAlertAction(title: "Cancel", style: .cancel) { _ in done(nil) })
        box.addAction(UIAlertAction(title: "OK", style: .default) { [weak box] _ in done(box?.textFields?.first?.text ?? "") })
        present(box, animated: true)
    }
}
