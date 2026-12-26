$ErrorActionPreference = "Stop"
$pkg = "$PWD\pkg"; mkdir "$pkg\Hub","$pkg\Parts" -Force | Out-Null
foreach ($s in Get-ChildItem dist/apps/*.exe) {
  $a = if ($s.Name -like "AnySync*") { @("/S") } else { @("/VERYSILENT","/SUPPRESSMSGBOXES","/NORESTART","/NOLAUNCH=1") }
  Start-Process $s.FullName $a -Wait
}
$progs = "$env:LOCALAPPDATA\Programs"
for ($i=0; $i -lt 120 -and -not (Test-Path "$progs\anysync\Uninstall AnySync.exe"); $i++) { Start-Sleep 1 }
Start-Sleep 10
Get-ChildItem $progs
foreach ($d in "PiPrompter","Multicam Viewer","anysync") { Get-Process | Where-Object { $_.Path -like "$progs\$d\*" } | Stop-Process -Force; Copy-Item "$progs\$d" "$pkg\Parts\$d" -Recurse }
# gone from the ordinary place, so only the package can be what runs
Start-Sleep 2; foreach ($d in "PiPrompter","Multicam Viewer","anysync") { Rename-Item "$progs\$d" "$d-gone" }
Remove-Item "$env:LOCALAPPDATA\GorillaGear" -Recurse -Force -ErrorAction SilentlyContinue
Copy-Item dist/gorillagear-studio.exe "$pkg\Hub\"
Copy-Item packaging/studio-1024.png "$pkg\logo.png"; Copy-Item trial/AppxManifest.xml $pkg
$sdk = (Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\makeappx.exe" | Select-Object -Last 1).DirectoryName
& "$sdk\makeappx.exe" pack /o /d $pkg /p studio.msix | Select-Object -Last 5; if ($LASTEXITCODE) { throw "makeappx" }
"{0:N0} bytes" -f (Get-Item studio.msix).Length
$c = New-SelfSignedCertificate -Type Custom -Subject "CN=Trial" -KeyUsage DigitalSignature -CertStoreLocation Cert:\CurrentUser\My -TextExtension @("2.5.29.37={text}1.3.6.1.5.5.7.3.3","2.5.29.19={text}")
Export-Certificate -Cert "Cert:\CurrentUser\My\$($c.Thumbprint)" -FilePath trial.cer | Out-Null; Import-Certificate trial.cer -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
& "$sdk\signtool.exe" sign /fd SHA256 /sha1 $c.Thumbprint studio.msix; if ($LASTEXITCODE) { throw "signtool" }
Add-AppxPackage studio.msix
$f = (Get-AppxPackage Trial.Studio).PackageFamilyName; "installed $f"
function State { (Invoke-RestMethod http://127.0.0.1:8070/api/state).apps | Select-Object id,version,installed,running | Format-Table | Out-String }
function Try-Ping($p) { for ($i=0; $i -lt 60; $i++) { try { return (Invoke-RestMethod "http://127.0.0.1:$p/api/ping") } catch { Start-Sleep 1 } }; "NO ANSWER on $p" }
Start-Process "shell:AppsFolder\$f!hub"; Try-Ping 8070 | Out-String
Start-Process "shell:AppsFolder\$f!piprompter"; Try-Ping 8000 | Out-String
Start-Process "shell:AppsFolder\$f!multicam"; Try-Ping 8080 | Out-String
Start-Process "shell:AppsFolder\$f!anysync"; Start-Sleep 25
State
Get-Process | Where-Object { $_.Path -like "*WindowsApps\Trial*" } | Select-Object Name,Path | Format-Table -Wrap | Out-String -Width 220
"== close the parts, then open them from the hub"
Get-Process PiPrompter,"Multicam Viewer",AnySync -ErrorAction SilentlyContinue | Stop-Process -Force; Start-Sleep 8
State
foreach ($a in "piprompter","multicam","anysync") { try { Invoke-RestMethod "http://127.0.0.1:8070/api/apps/$a/open" -Method Post -ContentType "application/json" -Body '{"mode":"window"}' | Out-String } catch { "open $a failed: $_" } }
Start-Sleep 40; State
"== where things were written"
foreach ($d in "$env:LOCALAPPDATA\GorillaGear","$env:APPDATA\anysync","$env:USERPROFILE\PiPrompter","$env:USERPROFILE\.multicam","$env:LOCALAPPDATA\Packages\$f\LocalCache") { "$d : $(Test-Path $d)"; Get-ChildItem $d -Depth 2 -ErrorAction SilentlyContinue | Select-Object -First 25 -ExpandProperty FullName }
$log = "$env:USERPROFILE\PiPrompter\logs\piprompter.log"; if (Test-Path $log) { Get-Content $log -Tail 25 }
"== Microsoft's own check"
$wack = "${env:ProgramFiles(x86)}\Windows Kits\10\App Certification Kit\appcert.exe"
if (Test-Path $wack) { & $wack reset | Out-Null; & $wack test -appxpackagepath "$PWD\studio.msix" -reportoutputpath "$PWD\wack.xml" | Select-Object -Last 15; if (Test-Path wack.xml) { [xml]$r = Get-Content wack.xml; "overall $($r.REPORT.OVERALL_RESULT)"; $r.SelectNodes("//TEST") | ForEach-Object { "$($_.RESULT.InnerText.Trim()) $($_.OPTIONAL) $($_.NAME)"; if ($_.RESULT.InnerText -notmatch "PASS") { $_.MESSAGES.MESSAGE | Select-Object -First 12 | ForEach-Object { "    $($_.TEXT)" } } } } } else { "not here" }
exit 0
