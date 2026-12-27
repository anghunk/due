"""Patch the pinned host at compile time, leaving the Go cache intact."""
import sys,pathlib
root,out=map(pathlib.Path,sys.argv[1:3])
dev = sys.argv[3:] == ['--dev']
if dev:
    import shutil, subprocess, tempfile
    out.mkdir(exist_ok=True)
    cli = out.resolve() / 'due-mygo.exe'
    temp = tempfile.TemporaryDirectory(prefix='due-host-')
    out = pathlib.Path(temp.name)
    shutil.copytree(root, out/'host', copy_function=shutil.copyfile)
src=root/'cmd/mygo/android.go'
text=src.read_text().replace(', "android.permission.POST_NOTIFICATIONS"','').replace('android:label="${mygoAppName}"','android:allowBackup="false" android:fullBackupContent="false" android:dataExtractionRules="@xml/extraction_rules" android:label="${mygoAppName}"')
text=text.replace('<manifest xmlns:android=', '<manifest xmlns:tools="http://schemas.android.com/tools" xmlns:android=')
text=text.replace('    <application\n        android:allowBackup', '''    <uses-permission android:name="android.permission.FOREGROUND_SERVICE" tools:node="remove"/>
    <application
        android:allowBackup''').replace('        <activity\n            android:name="dev.mygo.MyGoActivity"', '''        <service android:name="dev.mygo.KeepRunningService" tools:node="remove"/>
        <receiver android:name="dev.mygo.NotificationActionReceiver" tools:node="remove"/>
        <activity
            android:name="dev.mygo.MyGoActivity"''')
# Use MyGo's launcher alias for Sea and add two disabled alternatives.
res = out/'host/internal/mobile/android/app/src/main/res'
(res/'drawable').mkdir(parents=True, exist_ok=True)
(res/'mipmap-anydpi-v26').mkdir(parents=True, exist_ok=True)
gradient = pathlib.Path('android/due_gradient.xml').read_text()
marker = 'for _, x := range plugins.manifestApplication() {'
assert text.count(marker) == 1
for name, colors in {'Lime': ('#A0EF76','#21C6A2','#007281'),
                     'Sunset': ('#FFDB76','#FF9878','#C972C7')}.items():
    icon = 'due_' + name.lower()
    layer = gradient
    for original, replacement in zip(('#73F0C5','#13B8CA','#385CE1'), colors):
        assert original in layer
        layer = layer.replace(original, replacement)
    (res/'drawable'/f'{icon}_background.xml').write_text(layer)
    (res/'mipmap-anydpi-v26'/f'{icon}.xml').write_text(f'''<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@drawable/{icon}_background" />
    <foreground android:drawable="@mipmap/ic_launcher_foreground" />
</adaptive-icon>
''')
    text = text.replace(marker, f'''fmt.Fprintf(&b, `        <activity-alias
            android:name="app.shanye.due.Launcher{name}"
            android:icon="@mipmap/{icon}"
            android:enabled="false"
            android:targetActivity="dev.mygo.MyGoActivity"
            android:exported="true">
%s        </activity-alias>
`, launcher)
    ''' + marker)

# Keep the UI in its own stable task when the active launcher alias changes.
marker = 'if alias != "" {'
assert text.count(marker) == 1
text = text.replace(marker, '''b.WriteString(`        <activity android:name="dev.mygo.DueLauncher"
            android:exported="false" android:taskAffinity=""
            android:excludeFromRecents="true" android:theme="@android:style/Theme.NoDisplay" />
`)
    ''' + marker)
text = text.replace('android:targetActivity="dev.mygo.MyGoActivity"',
                    'android:targetActivity="dev.mygo.DueLauncher"')
# MyGo's adaptiveIcon.background only supports a solid fallback color.
assert '@color/ic_launcher_background' in text
text = text.replace('@color/ic_launcher_background', '@drawable/due_gradient')
assert 'xmlns:tools' in text and 'allowBackup' in text
if dev:
    # MyGo adds .dev to the application ID. DueIcons derives aliases from it.
    text = text.replace('app.shanye.due.Launcher', 'app.shanye.due.dev.Launcher')
    text = text.replace('alias := c.Android.LauncherAlias', 'alias := c.Identifier + ".LauncherSea"')
    # Do not erase unrelated phone logs when reloading the development app.
    text = text.replace('adb(s.device.id, "logcat", "-c").Run()', '')
(out/'android.go').write_text(text)

# Keep the installer private to the host. No intent filter accepts this command.
host = out/'host/internal/mobile/android/mygo/src/main/java/dev/mygo/HostImpl.kt'
source = host.read_text()
marker = 'val r = OpenURLReply()'
assert source.count(marker) == 1
host.write_text(source.replace(marker, marker + '''
        if (c.url.startsWith("due-icon:")) {
            r.ok = DueIcons.handle(app, c.url.removePrefix("due-icon:"))
            return r
        }
        if (c.url.startsWith("due-install:")) {
            r.ok = DueInstaller.launch(activity, c.url.removePrefix("due-install:"))
            return r
        }'''))

if dev:
    for name in ('DueInstaller.kt', 'DueIcons.kt'):
        shutil.copyfile(pathlib.Path('android')/name, host.parent/name)
    (res/'xml').mkdir(exist_ok=True)
    shutil.copyfile('android/due_gradient.xml', res/'drawable/due_gradient.xml')
    shutil.copyfile('android/extraction_rules.xml', res/'xml/extraction_rules.xml')
    shutil.copyfile(out/'android.go', out/'host/cmd/mygo/android.go')
    subprocess.run(['go', 'build', '-trimpath', '-o', str(cli), './cmd/mygo'],
                   cwd=out/'host', check=True)
    temp.cleanup()
