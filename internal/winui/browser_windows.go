package winui

import (
	"unsafe"
)

// dingTalkSecurityDocURL is the official guide for adding a DingTalk group
// robot and configuring its security settings (keyword and signing secret).
const dingTalkSecurityDocURL = "https://open.dingtalk.com/document/robots/customize-robot-security-settings"

var pShellExecute = shell.NewProc("ShellExecuteW")

// openURL asks Windows to open the URL with the user's default browser.
// ShellExecuteW returns a value greater than 32 on success.
func openURL(url string) bool { return openShellTarget(url) }

// openShellTarget opens a URL or a known directory via its Windows shell association.
func openShellTarget(path string) bool {
	verb, target := utf16("open"), utf16(path)
	result, _, _ := pShellExecute.Call(0,
		uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1) // SW_SHOWNORMAL
	return result > 32
}
