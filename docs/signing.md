# Signing Studio

Until Studio is signed, Windows and macOS warn people when they open the installer.

## Mac

A Mac opens an installer without a warning when it is signed with a Developer ID from an Apple Developer account and Apple has checked it. The build does both by itself (`packaging/sign_mac.py`) once the repository has a secret called `MAC_SIGNING`. All the apps are signed there, so the other repositories need nothing.

Only the account's owner can make that secret. It takes about 20 minutes, once, on a Mac, or on Windows with [Git](https://git-scm.com/downloads/win) (open Git Bash there instead of Terminal).

1. Download [mac-signing.sh](../packaging/mac-signing.sh) to your Downloads folder. Open Terminal and run `bash ~/Downloads/mac-signing.sh`. It makes a folder called **Studio signing** in your home folder, with a file for Apple in it.
2. Open [Apple's certificates page](https://developer.apple.com/account/resources/certificates/add). Under Software, pick **Developer ID**, then **Developer ID Application**. If it asks for a profile type, pick **G2 Sub-CA**. Choose the file `request.certSigningRequest` from that folder, then download the certificate into the same folder.
3. Do step 2 again, with **Developer ID Installer** and the same file.
4. Open [App Store Connect, Users and Access, Integrations](https://appstoreconnect.apple.com/access/integrations/api). Under **Team Keys**, make a key called "Studio signing" with the **Developer** role. Download it into the same folder. Apple lets you download it once. Copy the **Issuer ID** at the top of that page.
5. In Terminal, run `bash ~/Downloads/mac-signing.sh finish` and paste the Issuer ID when it asks. It copies one long line.
6. Open [a new secret for this repository](https://github.com/sleeypyshoes/gorillagear-studio/settings/secrets/actions/new). The name is `MAC_SIGNING`. Paste the line as the secret and press **Add secret**.

Keep the **Studio signing** folder somewhere private with a backup, and never send it to anyone. Whoever has it can sign programs in your name.

The certificates carry the account holder's name, and a person who looks at the installer's signature can see it. The build uses them only when it is run by hand on `main`, never for a pull request. An installer that is out already opens only while its installer certificate is valid, so make a new one, and a new release, before it runs out.

After that, run the Installers workflow on `main` without "publish": its Mac jobs should end with "signed and checked by Apple". Then take the "It isn't signed by Apple" part out of `packaging/release-notes.md`.
