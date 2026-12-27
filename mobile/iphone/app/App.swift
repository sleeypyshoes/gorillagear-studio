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
final class Screen: UIViewController, WKNavigationDelegate, WKUIDelegate, UITextFieldDelegate {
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
    private let field = UITextField()

    override var prefersStatusBarHidden: Bool { true }
    override var prefersHomeIndicatorAutoHidden: Bool { true }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Look.bg
        let c = WKWebViewConfiguration()
        c.allowsInlineMediaPlayback = true
        c.mediaTypesRequiringUserActionForPlayback = []
        c.applicationNameForUserAgent = "GorillaGearStudio/0.1.0"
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
        if last == "here" { here() } else if let at = URL(string: last), at.host != nil { join(at) } else { offer() }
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
        fill([
            button("Run Studio on this \(UIDevice.current.model)", main: true) { [weak self] in self?.here() },
            label("Nothing else needed. Your scripts and shoots stay on it.", 14, Look.muted),
            button("Join a Raspberry Pi or computer") { [weak self] in self?.look() },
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
            let all = await Studios.find()
            guard let self, !Task.isCancelled else { return }
            say.text = all.isEmpty ? "None found. Check that both are on the same Wi-Fi and that Studio may use your local network (Settings, Apps), or type the address."
                : "Pick one, or type an address."
            for one in all { found.addArrangedSubview(self.button("\(one.name)  \(one.base.host ?? "")", main: true) { [weak self] in self?.join(one.base) }) }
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
            if there != nil { self.join(at) } else { say.text = "Studio didn't answer at \(at.host ?? "")." }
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

    private func join(_ at: URL) {
        UserDefaults.standard.set(at.absoluteString, forKey: "where")
        showing = at
        waiting("Waiting for \(at.host ?? ""). Is it on, and on this Wi-Fi?")
        page.load(URLRequest(url: at))
    }

    private func ours(_ url: URL) -> Bool {
        guard let host = url.host else { return url.absoluteString.hasPrefix("about:") }
        return host == showing?.host || showing == OnThisPhone.address && host == "localhost"
    }

    func webView(_ v: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler decide: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url, action.targetFrame?.isMainFrame ?? true, !ours(url) else { return decide(.allow) }
        if url.scheme == "https" || url.scheme == "http" { UIApplication.shared.open(url) }
        decide(.cancel)
    }

    /// A link that asks for a new window opens in this one.
    func webView(_ v: WKWebView, createWebViewWith c: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if action.targetFrame == nil { v.load(action.request) }
        return nil
    }

    func webView(_ v: WKWebView, didCommit navigation: WKNavigation!) {
        guard showing != nil else { return }
        page.isHidden = false
        stack.isHidden = true
    }

    #if targetEnvironment(simulator)
    /// For try_it.sh, which has no fingers: each section in turn, long enough for a picture.
    func webView(_ v: WKWebView, didFinish navigation: WKNavigation!) {
        guard let tour = ProcessInfo.processInfo.environment["GORILLAGEAR_TOUR"] else { return }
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
        }
    }
    #endif

    /// One of the apps is still starting, or the Pi is off or out of reach.
    func webView(_ v: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        guard let at = showing, (error as NSError).code != NSURLErrorCancelled else { return }
        let again = (error as NSError).userInfo[NSURLErrorFailingURLErrorKey] as? URL ?? at
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in
            guard let self, self.showing == at else { return }
            self.page.load(URLRequest(url: again))
        }
    }

    /// iOS took the page's memory back.
    func webViewWebContentProcessDidTerminate(_ v: WKWebView) { v.reload() }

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
}
