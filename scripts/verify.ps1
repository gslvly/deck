param([string]$Distro, [string]$Bridge, [string]$Part)
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$dir = "$PSScriptRoot\$Part"
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public static class W {
  public struct R { public int L, T, Rt, B; }
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindowEx(IntPtr p, IntPtr a, string c, string t);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
}
'@
[void][W]::SetProcessDPIAware()

# 一个进程连同它所有子进程的内存。工作集合计会重复算共享部分，偏大
function Mem([int]$root) {
  $all = Get-CimInstance Win32_Process -Property ProcessId, ParentProcessId
  $ids = @($root)
  do { $n = $ids.Count; $ids += @($all | Where-Object { $ids -contains $_.ParentProcessId -and $ids -notcontains $_.ProcessId } | ForEach-Object { $_.ProcessId }) } while ($ids.Count -gt $n)
  $ps = @(Get-Process -Id $ids -ErrorAction SilentlyContinue)
  '{0} 个进程，私有内存 {1:N0} MB，工作集合计 {2:N0} MB' -f $ps.Count, (($ps | Measure-Object PrivateMemorySize64 -Sum).Sum / 1MB), (($ps | Measure-Object WorkingSet64 -Sum).Sum / 1MB)
}

# 只截自测进程自己的窗口，同名的别的窗口跳过
function Shot([string]$title, [string]$file, [int]$from = $p.Id) {
  $h = [IntPtr]::Zero; $owner = 0
  do { $h = [W]::FindWindowEx([IntPtr]::Zero, $h, [NullString]::Value, $title); [void][W]::GetWindowThreadProcessId($h, [ref]$owner) } while ($h -ne [IntPtr]::Zero -and $owner -ne $from)
  if ($h -eq [IntPtr]::Zero) { throw "找不到窗口：$title" }
  $r = New-Object W+R
  [void][W]::GetWindowRect($h, [ref]$r)
  $bmp = New-Object Drawing.Bitmap ($r.Rt - $r.L), ($r.B - $r.T)
  $g = [Drawing.Graphics]::FromImage($bmp); $dc = $g.GetHdc()
  [void][W]::PrintWindow($h, $dc, 2)
  $g.ReleaseHdc($dc); $bmp.Save($file)
}

# places 会再开一个连服务器的窗口，它的进程号写在 far.json 里
function Far { if (Test-Path "$dir\far.json") { (Get-Content "$dir\far.json" -Raw -Encoding UTF8 | ConvertFrom-Json).pid } }

# 自测写注册表的地方。进程中途死掉也要清干净，所以在这里清
$testKey = @{ explorer = 'HKCU:\Software\DeckWebSelfTest'; autostart = 'HKCU:\Software\DeckWebSelfTest-autostart' }[$Part]
function ClearTestKey { if ($testKey -and (Test-Path $testKey)) { Remove-Item $testKey -Recurse -Force } }
ClearTestKey

$start = @('--distro', $Distro, '--bridge', $Bridge, '--part', $Part, '--selftest', "`"$dir\result.json`"")
$cwd = $PSScriptRoot
# 没开着时从右键启动：带着文件夹，当前目录也是它
if ($Part -eq 'explorer') { $cwd = (Get-Item "$dir\冷 启动").FullName; $start += "`"$cwd`"" }
if ($Part -eq 'autostart') { $start += '--hidden' }
$p = Start-Process "$PSScriptRoot\DeckWeb.exe" -PassThru -WorkingDirectory $cwd -ArgumentList $start
try {
  for ($i = 0; $i -lt 600 -and !(Test-Path "$dir\result.json") -and !$p.HasExited; $i++) { Start-Sleep -Milliseconds 100 }
  if (!(Test-Path "$dir\result.json")) { throw '自测没有写出结果' }
  Start-Sleep -Milliseconds 800
  Get-Content "$dir\result.json" -Raw -Encoding UTF8 | ConvertFrom-Json | ConvertTo-Json -Depth 5
  Shot 'Deck' "$dir\shot.png"
  if ($far = Far) { Shot 'Deck — 测试机' "$dir\far.png" $far }
  Shot 'Deck 入口' "$dir\dock.png"
  "DeckWeb: $(Mem $p.Id)"
  Get-Process Deck -ErrorAction SilentlyContinue | ForEach-Object { "Deck:    $(Mem $_.Id)" }
} finally {
  if ($Part -eq 'places') { cmdkey /list | Select-String 'LegacyGeneric:target=DeckWebSelfTest:\S+' | ForEach-Object { [void](cmdkey "/delete:$($_.Matches[0].Value)") } }
  if ($far = Far) { Stop-Process -Id $far -Force -ErrorAction SilentlyContinue }
  if (!$p.HasExited) { Stop-Process -Id $p.Id -Force; $p.WaitForExit() }
  ClearTestKey
}
