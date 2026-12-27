//go:build android && cgo

package main

/*
#cgo LDFLAGS: -llog
#include <stdlib.h>

extern int missu_jni_has_callback(void);
extern char* missu_cb_verify_challenge(const char* reqJson, char** errOut);
extern char* missu_cb_load_credentials(char** errOut);
extern char* missu_cb_clear_credentials(void);
extern char* missu_cb_sync_cookies(const char* cookiesJson);
*/
import "C"

import (
	"errors"
	"unsafe"
)

// androidHostCallbacks 通过 jni_bridge.c 的跳板回调 Android Kotlin 宿主。
type androidHostCallbacks struct{}

func (androidHostCallbacks) VerifyChallenge(reqJSON string) (string, error) {
	cReq := C.CString(reqJSON)
	defer C.free(unsafe.Pointer(cReq))

	var cErr *C.char
	cRes := C.missu_cb_verify_challenge(cReq, &cErr)
	if cErr != nil {
		msg := C.GoString(cErr)
		C.free(unsafe.Pointer(cErr))
		if cRes != nil {
			C.free(unsafe.Pointer(cRes))
		}
		return "", errors.New(msg)
	}
	if cRes == nil {
		return "", nil
	}
	res := C.GoString(cRes)
	C.free(unsafe.Pointer(cRes))
	return res, nil
}

func (androidHostCallbacks) LoadCredentials() (string, error) {
	var cErr *C.char
	cRes := C.missu_cb_load_credentials(&cErr)
	if cErr != nil {
		msg := C.GoString(cErr)
		C.free(unsafe.Pointer(cErr))
		if cRes != nil {
			C.free(unsafe.Pointer(cRes))
		}
		return "", errors.New(msg)
	}
	if cRes == nil {
		return "", nil
	}
	res := C.GoString(cRes)
	C.free(unsafe.Pointer(cRes))
	return res, nil
}

func (androidHostCallbacks) ClearCredentials() error {
	cErr := C.missu_cb_clear_credentials()
	if cErr != nil {
		msg := C.GoString(cErr)
		C.free(unsafe.Pointer(cErr))
		return errors.New(msg)
	}
	return nil
}

func (androidHostCallbacks) SyncCookiesToWebView(cookiesJSON string) error {
	cCookies := C.CString(cookiesJSON)
	defer C.free(unsafe.Pointer(cCookies))

	cErr := C.missu_cb_sync_cookies(cCookies)
	if cErr != nil {
		msg := C.GoString(cErr)
		C.free(unsafe.Pointer(cErr))
		return errors.New(msg)
	}
	return nil
}

//export missu_start_core
func missu_start_core(cfgJSON *C.char, errOut **C.char) *C.char {
	if errOut != nil {
		*errOut = nil
	}
	cfg := ""
	if cfgJSON != nil {
		cfg = C.GoString(cfgJSON)
	}
	var cb HostCallbacks
	if C.missu_jni_has_callback() != 0 {
		cb = androidHostCallbacks{}
	}
	infoJSON, err := defaultController.Start(cfg, cb)
	if err != nil {
		if errOut != nil {
			*errOut = C.CString(err.Error())
		}
		return nil
	}
	return C.CString(infoJSON)
}

//export missu_stop_core
func missu_stop_core() {
	defaultController.Stop()
}

//export missu_set_content_language
func missu_set_content_language(lang *C.char) {
	if lang == nil {
		return
	}
	defaultController.SetContentLanguage(C.GoString(lang))
}

//export missu_sync_cookies
func missu_sync_cookies(cookiesJSON *C.char) *C.char {
	if cookiesJSON == nil {
		return nil
	}
	if err := defaultController.SyncCookiesFromWebView(C.GoString(cookiesJSON)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

//export missu_export_cookies
func missu_export_cookies(rawURL *C.char, errOut **C.char) *C.char {
	if errOut != nil {
		*errOut = nil
	}
	u := ""
	if rawURL != nil {
		u = C.GoString(rawURL)
	}
	out, err := defaultController.ExportCookies(u)
	if err != nil {
		if errOut != nil {
			*errOut = C.CString(err.Error())
		}
		return nil
	}
	return C.CString(out)
}

//export missu_free_string
func missu_free_string(ptr *C.char) {
	if ptr != nil {
		C.free(unsafe.Pointer(ptr))
	}
}
