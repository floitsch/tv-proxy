package main

/*
#cgo LDFLAGS: -llog
#include <android/log.h>
#include <jni.h>
static void logMessage(const char* msg) {
    __android_log_write(ANDROID_LOG_INFO, "TVProxy", msg);
}
#include <stdlib.h>
static char* readString(JNIEnv* env,jstring s) {
 return (char*)(*env)->GetStringUTFChars(env,s,NULL);
}
static void releaseString(JNIEnv* env,jstring s,char* p) {
 (*env)->ReleaseStringUTFChars(env,s,p);
}
static jstring result(JNIEnv* env,char* s) {
 return (*env)->NewStringUTF(env,s);
}
*/
import "C"
import (
	"fmt"
	"sync"
	"tvproxy/backend"
	"unsafe"
)

func init() {
	backend.Log = func(format string, args ...any) {
		msg := C.CString(fmt.Sprintf(format, args...))
		defer C.free(unsafe.Pointer(msg))
		C.logMessage(msg)
	}
}

var lock sync.Mutex
var stop func()

//export Java_org_loitsch_tvproxy_ProxyService_startNative
func Java_org_loitsch_tvproxy_ProxyService_startNative(env *C.JNIEnv, obj C.jobject, ip C.jstring, index C.jint, base, key, raw C.jstring, mode C.jboolean) C.jstring {
	lock.Lock()
	defer lock.Unlock()
	if stop != nil {
		stop()
		stop = nil
	}
	read := func(s C.jstring) string {
		p := C.readString(env, s)
		defer C.releaseString(env, s, p)
		return C.GoString(p)
	}
	shutdown, n, e := backend.Start(read(ip), int(index), read(base), read(key), read(raw), mode != 0)
	stop = shutdown
	msg := fmt.Sprintf("Sharing %d videos on Wi-Fi", n)
	if e != nil {
		msg = "Error: " + e.Error()
	}
	p := C.CString(msg)
	defer C.free(unsafe.Pointer(p))
	return C.result(env, p)
}

//export Java_org_loitsch_tvproxy_ProxyService_stopNative
func Java_org_loitsch_tvproxy_ProxyService_stopNative(env *C.JNIEnv, obj C.jobject) {
	lock.Lock()
	defer lock.Unlock()
	if stop != nil {
		stop()
		stop = nil
	}
}
func main() {}
