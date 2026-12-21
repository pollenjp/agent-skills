# 構成図の JSON を、読み込んだ状態の公開エディタ (pJPD / pollenjp/pjpd の GitHub Pages) でブラウザに開く (Windows)。
# Linux・macOS・WSL は隣の open.sh (WSL では open.sh がこの script を powershell.exe で打つ)。URL の形と出す文は open.sh と同じ。
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File open.ps1 [-Lang ja|en] [-Step <N>] [-Print] [-BaseUrl <URL>] [-MaxUrl <字数>] <図>.json
#
# URL の形 (エディタとの約束。変えるときはエディタの側と揃える):
#   <base>?lang=ja#load=<payload>   payload = JSON のファイルのバイト列を gzip し、base64url (+ → -・/ → _・= の詰め物なし) にしたもの
#   <base>?lang=ja#file=<パス>       #load= の URL が上限を超えたときの保険。パスは encodeURIComponent した絶対パス
#   どちらの後ろにも &step=<N> を付けられる (-Step)。N はエディタの手順のバーと同じ番号で、0 が図の全体、
#                                   1 から手順 (図の steps) の数までが手順。範囲の外は開かずに止まる (終了コード 2)
#
# 開き方と上限 (-MaxUrl の既定):
#   既定のブラウザの exe を解けたとき   その exe を CreateProcess で直に起こす (handle を継がせない)。上限はコマンド行の
#                                      上限 32,767 字から exe のパスと引数の分を引いた値 (32,000 まで)
#   解けないとき (ストアのアプリなど)     Start-Process <URL> (ShellExecute)。ShellExecute は 2,048 字ほどで切ることがある
#                                      (INTERNET_MAX_URL_LENGTH) ので、上限は 2,000
#   -Print                             開かずに URL を stdout に出す (上限は 32,000)
#   (テスト用: 環境変数 PJPD_OPENER=none で、開かずに URL を出す。旧 PJP_ARCH_EDITOR_OPENER にもフォールバック。Windows でない pwsh も none)
#
# #file= で開くときは、パスを Set-Clipboard でクリップボードにも入れる。
# 図の JSON のトップに editor が無ければ、stderr に注意を 1 行出す (開くのは止めない)。
# 終了コード: 0 開いた・URL を出した / 1 開けなかった (JSON として読めないなど) / 2 引数の誤り (-Step が図の手順の外も)
#
# Windows PowerShell 5.1 は BOM の無い UTF-8 を ANSI (CP932) で読むので、BOM つきの UTF-8 で置く。
param(
  [Parameter(Mandatory = $true, Position = 0)][string]$Path,
  [string]$Lang = 'ja',
  # 文字で受けて自分で確かめる ([int] だと誤った値で param の束縛が落ち、終了コードが 2 にならない)
  [string]$Step = '',
  [switch]$Print,
  [string]$BaseUrl = 'https://pollenjp.github.io/pjpd/',
  [int]$MaxUrl = 0
)
$ErrorActionPreference = 'Stop'

# 日本語の文を、パイプの先 (Claude Code・WSL) へ UTF-8 で渡す
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false } catch { }

$DefaultMaxUrl = 32000
$ShellExecuteMaxUrl = 2000
$UrlHeadLen = 100

function Write-Err([string]$Message) {
  [Console]::Error.WriteLine("open.ps1: $Message")
}

function Format-Count([int]$N) {
  return $N.ToString('N0', [Globalization.CultureInfo]::InvariantCulture)
}

if ($Lang -ne 'ja' -and $Lang -ne 'en') {
  Write-Err "-Lang は ja か en です: $Lang"
  exit 2
}
$stepGiven = $PSBoundParameters.ContainsKey('Step')
if ($stepGiven -and $Step -notmatch '^(0|[1-9][0-9]{0,8})$') {
  Write-Err "-Step は 0 以上の整数です: $Step"
  exit 2
}
if ($MaxUrl -lt 0) {
  Write-Err "-MaxUrl は正の整数です: $MaxUrl"
  exit 2
}

######################
# JSON を確かめる     #
######################

if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
  Write-Err "図の JSON がありません: $Path"
  exit 1
}
$full = (Resolve-Path -LiteralPath $Path).ProviderPath
$utf8 = New-Object System.Text.UTF8Encoding $false
$text = [IO.File]::ReadAllText($full, $utf8)
$jsonOk = $false
if ($text.Trim()) {
  try {
    $doc = ConvertFrom-Json -InputObject $text
    $jsonOk = $true
  } catch {
    $jsonErr = $_.Exception.Message
  }
}
if (-not $jsonOk) {
  Write-Err "JSON として読めないので開きません: $full"
  if ($jsonErr) { [Console]::Error.WriteLine($jsonErr) }
  exit 1
}

# -Step は図の手順の数 (steps の長さ。配列でなければ 0) までに限る。エディタも範囲の外はエラーにするので、開く前に止める
$stepPart = ''
if ($stepGiven) {
  $nSteps = 0
  if ($doc -is [Management.Automation.PSCustomObject] -and $doc.PSObject.Properties['steps']) {
    $s = $doc.PSObject.Properties['steps'].Value
    # ConvertFrom-Json は配列を object[] で返す (要素が 1 つでも)。配列でなければ 0 と見る
    if ($s -is [Array]) { $nSteps = $s.Length }
  }
  if ([long]$Step -gt $nSteps) {
    if ($nSteps -eq 0) {
      Write-Err "-Step $Step は使えません。この図には手順 (steps) がありません: $full"
    } else {
      Write-Err "-Step $Step は使えません。0 (全体) から $nSteps (手順の数) までにしてください: $full"
    }
    exit 2
  }
  $stepPart = "&step=$Step"
}

# 図の JSON のトップには editor (エディタの名前・repo・license) を書く (references/json-format.md の「editor」)。
# JSON だけを渡された人が、どのエディタで開くものかとエディタの license を辿れるようにするため。
# エディタは editor の有無によらず読むので、無くても止めず、終了コードも変えず、ファイルも書き換えない。注意だけ出す
if (-not ($doc -is [Management.Automation.PSCustomObject] -and $doc.PSObject.Properties['editor'])) {
  $jsonFormatMd = Join-Path (Join-Path (Split-Path $PSScriptRoot -Parent) 'references') 'json-format.md'
  Write-Err "注意: $full のトップに editor がありません。先頭に `"editor`": {`"name`": `"pJPD`", `"url`": `"https://github.com/pollenjp/pjpd`", `"license`": `"MIT`"} を足してください ($jsonFormatMd の「editor」)"
}

# 元の JSON は保存先にファイルで持つ (SKILL.md の (a))。URL はブラウザの履歴にしか残らず、相談で図を直すときも、
# ユーザーが何日も後に同じ図に戻るときも、元のファイルが要る。外のファイル (scratchpad など) でも止めはせず、注意だけ出す。
# WSL の open.sh から渡る \\wsl.localhost\…\.cache\pjp-diagram-pjpd\… も保存先と見る
$saveRoot = if ($env:LOCALAPPDATA) { Join-Path $env:LOCALAPPDATA 'pjp-diagram-pjpd' } else { $null }
$inSaveRoot = ($full -match '[\\/]\.cache[\\/]pjp-diagram-pjpd[\\/]')
if ($saveRoot -and $full.StartsWith($saveRoot.TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
  $inSaveRoot = $true
}
if (-not $inSaveRoot) {
  $shown = if ($saveRoot) { "$saveRoot\<id>\<id>.json" } else { '%LOCALAPPDATA%\pjp-diagram-pjpd\<id>\<id>.json' }
  Write-Err "注意: $full は保存先 ($shown) の外にあります。開いた後も、元の JSON を保存先に置いてください (URL はブラウザの履歴にしか残らない)"
}

################
# URL を作る    #
################

if ($BaseUrl.Contains('?')) {
  $pageUrl = "$BaseUrl&lang=$Lang"
} else {
  $pageUrl = "$BaseUrl" + "?lang=$Lang"
}

$bytes = [IO.File]::ReadAllBytes($full)
$ms = New-Object IO.MemoryStream
$gz = New-Object IO.Compression.GZipStream($ms, [IO.Compression.CompressionMode]::Compress)
$gz.Write($bytes, 0, $bytes.Length)
$gz.Close()
$payload = [Convert]::ToBase64String($ms.ToArray()).TrimEnd([char]'=').Replace('+', '-').Replace('/', '_')
# &step=N は #load= と #file= のどちらにも付け、URL の長さにも数える
$loadUrl = "$pageUrl#load=$payload$stepPart"

# 既定のブラウザの exe と引数の雛形 (%1 を URL に替える) を、Windows Shell API (AssocQueryStringW) で
# 指定スキーム (http / https) の関連付けから引く。引けなければ $null

function Get-UrlScheme([string]$Url) {
  $uri = $null
  if ($Url -and [Uri]::TryCreate($Url, [UriKind]::Absolute, [ref]$uri)) {
    $scheme = $uri.Scheme.ToLowerInvariant()
    if ($scheme -eq 'http' -or $scheme -eq 'https') {
      return $scheme
    }
  }
  return 'https'
}

# Win32 API (AssocQueryStringW・CreateProcessW) を必要になったときだけ読み込む (-Print / PJPD_OPENER=none では呼ばない)。
# CreateProcessW で handle を継がせずに起こす理由: .NET の Process.Start (UseShellExecute = false) は handle を継がせるので、
# ブラウザが初めて起きるときに呼んだ側 (Claude Code など) のパイプを握ったままになり、呼んだ側が返らなくなる
function Initialize-PjpdLauncher {
  if ('Pjpd.Launcher' -as [type]) { return }
  Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
namespace Pjpd {
  public static class Launcher {
    const uint ASSOCF_NOTRUNCATE = 0x00000020;
    const uint ASSOCF_VERIFY = 0x00000040;
    const int ASSOCSTR_COMMAND = 1;
    const int S_OK = 0;
    const int S_FALSE = 1;

    [DllImport("shlwapi.dll", CharSet = CharSet.Unicode)]
    static extern int AssocQueryStringW(
      uint flags,
      int str,
      string pszAssoc,
      string pszExtra,
      System.Text.StringBuilder pszOut,
      ref uint pcchOut
    );

    public static string GetAssocCommand(string scheme) {
      uint len = 0;
      uint flags = ASSOCF_NOTRUNCATE | ASSOCF_VERIFY;
      int hr = AssocQueryStringW(flags, ASSOCSTR_COMMAND, scheme, "open", null, ref len);
      if ((hr != S_OK && hr != S_FALSE) || len == 0) {
        return null;
      }
      var sb = new System.Text.StringBuilder((int)len);
      hr = AssocQueryStringW(flags, ASSOCSTR_COMMAND, scheme, "open", sb, ref len);
      if (hr != S_OK) {
        return null;
      }
      return sb.ToString();
    }

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    struct STARTUPINFO {
      public int cb; public string lpReserved; public string lpDesktop; public string lpTitle;
      public int dwX; public int dwY; public int dwXSize; public int dwYSize;
      public int dwXCountChars; public int dwYCountChars; public int dwFillAttribute; public int dwFlags;
      public short wShowWindow; public short cbReserved2; public IntPtr lpReserved2;
      public IntPtr hStdInput; public IntPtr hStdOutput; public IntPtr hStdError;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct PROCESS_INFORMATION { public IntPtr hProcess; public IntPtr hThread; public int dwProcessId; public int dwThreadId; }
    [DllImport("kernel32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
    static extern bool CreateProcessW(string app, System.Text.StringBuilder cmd, IntPtr pa, IntPtr ta, bool inherit,
      uint flags, IntPtr env, string cwd, ref STARTUPINFO si, out PROCESS_INFORMATION pi);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
    public static int Start(string exe, string cmdLine) {
      var si = new STARTUPINFO(); si.cb = Marshal.SizeOf(typeof(STARTUPINFO));
      PROCESS_INFORMATION pi;
      var sb = new System.Text.StringBuilder(cmdLine, cmdLine.Length + 1);
      // DETACHED_PROCESS (0x8) | CREATE_NEW_PROCESS_GROUP (0x200)
      if (!CreateProcessW(exe, sb, IntPtr.Zero, IntPtr.Zero, false, 0x208, IntPtr.Zero, null, ref si, out pi)) {
        return Marshal.GetLastWin32Error();
      }
      CloseHandle(pi.hThread); CloseHandle(pi.hProcess);
      return 0;
    }
  }
}
'@
}

function Resolve-BrowserCommand([string]$CommandLine) {
  if (-not $CommandLine) { return $null }
  $cmd = $CommandLine.Trim()
  if (-not $cmd) { return $null }
  if ($cmd.StartsWith('"')) {
    $end = $cmd.IndexOf('"', 1)
    if ($end -lt 0) { return $null }
    $exe = $cmd.Substring(1, $end - 1)
    $rest = $cmd.Substring($end + 1).Trim()
  } else {
    $sp = $cmd.IndexOf(' ')
    if ($sp -lt 0) { $exe = $cmd; $rest = '' } else { $exe = $cmd.Substring(0, $sp); $rest = $cmd.Substring($sp + 1).Trim() }
  }
  $exe = [Environment]::ExpandEnvironmentVariables($exe)
  if (-not $exe.ToLowerInvariant().EndsWith('.exe') -or -not (Test-Path -LiteralPath $exe -PathType Leaf)) { return $null }
  $rest = $rest.Replace('%*', '').Replace('%L', '%1').Replace('%l', '%1').Trim()
  if (-not $rest.Contains('%1')) { $rest = ($rest + ' "%1"').Trim() }
  return @{ Exe = $exe; ArgsTemplate = $rest }
}

function Get-DefaultBrowser([string]$Scheme = 'https') {
  try {
    Initialize-PjpdLauncher
    $cmd = [Pjpd.Launcher]::GetAssocCommand($Scheme)
  } catch {
    return $null
  }
  return Resolve-BrowserCommand $cmd
}

$opener = if ($env:PJPD_OPENER) { $env:PJPD_OPENER } else { $env:PJP_ARCH_EDITOR_OPENER }
$onWindows = ($PSVersionTable.PSVersion.Major -le 5) -or $IsWindows
$browser = $null
if ($Print) {
  $opener = 'print'
} elseif (-not $opener) {
  if (-not $onWindows) {
    $opener = 'none'
  } else {
    $browser = Get-DefaultBrowser (Get-UrlScheme $BaseUrl)
    if ($browser) { $opener = 'exe' } else { $opener = 'shell' }
  }
}
if ($opener -ne 'print' -and $opener -ne 'none' -and $opener -ne 'exe' -and $opener -ne 'shell') {
  Write-Err "知らない開き方です (PJPD_OPENER): $opener"
  exit 2
}

$limit = $MaxUrl
if ($limit -eq 0) {
  switch ($opener) {
    'exe' {
      # コマンド行 = "<exe>" <引数の雛形の %1 を URL に替えたもの>。終わりの NUL と余白の分も引く
      $overhead = $browser.Exe.Length + 3 + $browser.ArgsTemplate.Length - 2
      $limit = [Math]::Min($DefaultMaxUrl, 32767 - 1 - $overhead - 64)
    }
    'shell' { $limit = $ShellExecuteMaxUrl }
    default { $limit = $DefaultMaxUrl }
  }
}

if ($loadUrl.Length -le $limit) {
  $mode = 'load'
  $url = $loadUrl
  $why = "URL $(Format-Count $loadUrl.Length) 字 ≦ 上限 $(Format-Count $limit) 字"
} else {
  $mode = 'file'
  $url = "$pageUrl#file=" + [Uri]::EscapeDataString($full) + $stepPart
  $why = "#load= の URL が $(Format-Count $loadUrl.Length) 字で、上限 $(Format-Count $limit) 字を超えた"
}

if ($opener -eq 'print') {
  [Console]::Error.WriteLine("開き方: #$mode= ($why)")
  Write-Output $url
  exit 0
}
if ($opener -eq 'none') {
  Write-Output "開き方: なし (ブラウザを起こさない。ブラウザで次の URL を開いてください。$why)"
  Write-Output $url
  exit 0
}

##########
# 開く   #
##########

function Start-Detached([string]$Exe, [string]$Arguments) {
  Initialize-PjpdLauncher
  $cmdLine = '"' + $Exe + '" ' + $Arguments
  $rc = [Pjpd.Launcher]::Start($Exe, $cmdLine)
  if ($rc -ne 0) { throw "CreateProcess が落ちた (Win32 エラー $rc): $Exe" }
}

try {
  if ($opener -eq 'exe') {
    Start-Detached $browser.Exe $browser.ArgsTemplate.Replace('%1', $url)
    $how = "既定のブラウザ ($([IO.Path]::GetFileName($browser.Exe))) を直に起こした"
  } else {
    Start-Process $url
    $how = 'Start-Process で開いた'
  }
} catch {
  Write-Err "ブラウザを起こせなかった: $($_.Exception.Message)"
  Write-Output "ブラウザで次の URL を開いてください:"
  Write-Output $url
  exit 1
}

Write-Output "開き方: #$mode= ($why。$how)"
if ($url.Length -gt $UrlHeadLen) {
  Write-Output ("URL: " + $url.Substring(0, $UrlHeadLen) + "… (全 $(Format-Count $url.Length) 字。全体は -Print で出る)")
} else {
  Write-Output "URL: $url"
}
if ($mode -eq 'file') {
  $copied = $false
  try { Set-Clipboard -Value $full; $copied = $true } catch { }
  if ($copied) { Write-Output "パス: $full (クリップボードにも入れた)" } else { Write-Output "パス: $full" }
  Write-Output "ブラウザに出る帯の「このファイルを読む」のボタンを押し、開いたファイル選択で Alt+N (「ファイル名」の欄に移る) → Ctrl+V → Enter を押してください。"
}
