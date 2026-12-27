#ifdef __ANDROID__

#include <jni.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

// 全局 JVM 句柄与 UTF-8 字符串编解码缓存（仅在 JNI_OnLoad 初始化一次）。
static JavaVM* gVM = NULL;
static jclass gStringClass = NULL;
static jmethodID gStringGetBytesMid = NULL;
static jmethodID gStringInitMid = NULL;
static jstring gUtf8Charset = NULL;

// 回调全局引用与方法 ID 由互斥锁保护；真正调用 Java 方法前转为局部引用再释放锁，避免阻塞期间与 stopCore 竞态。
static pthread_mutex_t gCallbackMu = PTHREAD_MUTEX_INITIALIZER;
static jobject gCallback = NULL;
static jmethodID gVerifyChallengeMid = NULL;
static jmethodID gLoadCredentialsMid = NULL;
static jmethodID gClearCredentialsMid = NULL;
static jmethodID gSyncCookiesMid = NULL;

// 异常清理并提取可读错误信息，防止未决 Java 异常触发 ART CheckJNI 崩溃。
static char* jstring_to_utf8(JNIEnv* env, jstring jstr);

static char* consume_java_exception(JNIEnv* env) {
    if (!(*env)->ExceptionCheck(env)) {
        return NULL;
    }
    jthrowable exc = (*env)->ExceptionOccurred(env);
    (*env)->ExceptionClear(env);
    if (exc == NULL) {
        return strdup("java callback threw exception");
    }

    char* msg = NULL;
    jclass excClass = (*env)->GetObjectClass(env, exc);
    if (excClass != NULL) {
        jmethodID toStringMid = (*env)->GetMethodID(env, excClass, "toString", "()Ljava/lang/String;");
        if (toStringMid != NULL) {
            jstring jmsg = (jstring)(*env)->CallObjectMethod(env, exc, toStringMid);
            if ((*env)->ExceptionCheck(env)) {
                (*env)->ExceptionClear(env);
                if (jmsg != NULL) {
                    (*env)->DeleteLocalRef(env, jmsg);
                    jmsg = NULL;
                }
            }
            if (jmsg != NULL) {
                msg = jstring_to_utf8(env, jmsg);
                (*env)->DeleteLocalRef(env, jmsg);
            }
        } else if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
        }
        (*env)->DeleteLocalRef(env, excClass);
    } else if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
    }
    (*env)->DeleteLocalRef(env, exc);

    if (msg == NULL) {
        msg = strdup("java callback threw exception");
    }
    return msg;
}

// CRITICAL: 通过 String.getBytes("UTF-8") / new String(bytes, "UTF-8") 转换标准 UTF-8，
// 避免 ART CheckJNI 因 4 字节补充平面字符（Emoji/HTML 正文）在 NewStringUTF / GetStringUTFChars 上中止。
static char* jstring_to_utf8(JNIEnv* env, jstring jstr) {
    if (jstr == NULL) {
        return NULL;
    }
    if (gStringClass != NULL && gStringGetBytesMid != NULL && gUtf8Charset != NULL) {
        jbyteArray bytes = (jbyteArray)(*env)->CallObjectMethod(env, jstr, gStringGetBytesMid, gUtf8Charset);
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
            if (bytes != NULL) {
                (*env)->DeleteLocalRef(env, bytes);
            }
        } else if (bytes != NULL) {
            jsize len = (*env)->GetArrayLength(env, bytes);
            char* buf = (char*)malloc((size_t)len + 1);
            if (buf != NULL) {
                if (len > 0) {
                    (*env)->GetByteArrayRegion(env, bytes, 0, len, (jbyte*)buf);
                }
                buf[len] = '\0';
            }
            (*env)->DeleteLocalRef(env, bytes);
            return buf;
        }
    }

    const char* mutf = (*env)->GetStringUTFChars(env, jstr, NULL);
    if (mutf == NULL) {
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
        }
        return NULL;
    }
    char* dup = strdup(mutf);
    (*env)->ReleaseStringUTFChars(env, jstr, mutf);
    return dup;
}

static jstring utf8_to_jstring(JNIEnv* env, const char* utf8) {
    if (utf8 == NULL) {
        return NULL;
    }
    if (gStringClass != NULL && gStringInitMid != NULL && gUtf8Charset != NULL) {
        size_t len = strlen(utf8);
        jbyteArray bytes = (*env)->NewByteArray(env, (jsize)len);
        if (bytes != NULL) {
            if (len > 0) {
                (*env)->SetByteArrayRegion(env, bytes, 0, (jsize)len, (const jbyte*)utf8);
            }
            jstring result = (jstring)(*env)->NewObject(env, gStringClass, gStringInitMid, bytes, gUtf8Charset);
            (*env)->DeleteLocalRef(env, bytes);
            if ((*env)->ExceptionCheck(env)) {
                (*env)->ExceptionClear(env);
                if (result != NULL) {
                    (*env)->DeleteLocalRef(env, result);
                }
                return NULL;
            }
            return result;
        }
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
        }
    }
    return (*env)->NewStringUTF(env, utf8);
}

static void throw_runtime_exception(JNIEnv* env, const char* className, const char* msg) {
    if ((*env)->ExceptionCheck(env)) {
        return;
    }
    jclass exCls = (*env)->FindClass(env, className != NULL ? className : "java/lang/RuntimeException");
    if (exCls == NULL) {
        (*env)->ExceptionClear(env);
        exCls = (*env)->FindClass(env, "java/lang/RuntimeException");
    }
    if (exCls != NULL) {
        (*env)->ThrowNew(env, exCls, msg != NULL ? msg : "missu native bridge error");
        (*env)->DeleteLocalRef(env, exCls);
    }
}

// 将当前 Go OS 线程安全附加到 ART JVM；仅当本次主动附加时将 *didAttach 置 1，调用方负责配对 Detach。
static JNIEnv* attach_current_thread(int* didAttach) {
    *didAttach = 0;
    if (gVM == NULL) {
        return NULL;
    }
    JNIEnv* env = NULL;
    jint status = (*gVM)->GetEnv(gVM, (void**)&env, JNI_VERSION_1_6);
    if (status == JNI_OK) {
        return env;
    }
    if (status == JNI_EDETACHED) {
        if ((*gVM)->AttachCurrentThread(gVM, &env, NULL) == JNI_OK) {
            *didAttach = 1;
            return env;
        }
    }
    return NULL;
}

static void detach_if_needed(int didAttach) {
    if (didAttach && gVM != NULL) {
        (*gVM)->DetachCurrentThread(gVM);
    }
}

static void clear_callback_ref(JNIEnv* env) {
    pthread_mutex_lock(&gCallbackMu);
    jobject old = gCallback;
    gCallback = NULL;
    gVerifyChallengeMid = NULL;
    gLoadCredentialsMid = NULL;
    gClearCredentialsMid = NULL;
    gSyncCookiesMid = NULL;
    pthread_mutex_unlock(&gCallbackMu);

    if (old != NULL && env != NULL) {
        (*env)->DeleteGlobalRef(env, old);
    }
}

static int install_callback_ref(JNIEnv* env, jobject callback) {
    if (callback == NULL) {
        clear_callback_ref(env);
        return 1;
    }

    jclass cbCls = (*env)->GetObjectClass(env, callback);
    if (cbCls == NULL) {
        char* err = consume_java_exception(env);
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", err != NULL ? err : "failed to inspect callback class");
        free(err);
        return 0;
    }

    jmethodID verifyMid = (*env)->GetMethodID(env, cbCls, "verifyChallenge", "(Ljava/lang/String;)Ljava/lang/String;");
    if (verifyMid == NULL || (*env)->ExceptionCheck(env)) {
        char* err = consume_java_exception(env);
        (*env)->DeleteLocalRef(env, cbCls);
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", err != NULL ? err : "callback missing verifyChallenge(String):String");
        free(err);
        return 0;
    }

    jmethodID loadMid = (*env)->GetMethodID(env, cbCls, "loadCredentials", "()Ljava/lang/String;");
    if (loadMid == NULL || (*env)->ExceptionCheck(env)) {
        char* err = consume_java_exception(env);
        (*env)->DeleteLocalRef(env, cbCls);
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", err != NULL ? err : "callback missing loadCredentials():String");
        free(err);
        return 0;
    }

    jmethodID clearMid = (*env)->GetMethodID(env, cbCls, "clearCredentials", "()V");
    if (clearMid == NULL || (*env)->ExceptionCheck(env)) {
        char* err = consume_java_exception(env);
        (*env)->DeleteLocalRef(env, cbCls);
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", err != NULL ? err : "callback missing clearCredentials():Unit");
        free(err);
        return 0;
    }

    jmethodID syncMid = (*env)->GetMethodID(env, cbCls, "syncCookiesToWebView", "(Ljava/lang/String;)V");
    if (syncMid == NULL || (*env)->ExceptionCheck(env)) {
        char* err = consume_java_exception(env);
        (*env)->DeleteLocalRef(env, cbCls);
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", err != NULL ? err : "callback missing syncCookiesToWebView(String):Unit");
        free(err);
        return 0;
    }

    (*env)->DeleteLocalRef(env, cbCls);

    jobject globalCb = (*env)->NewGlobalRef(env, callback);
    if (globalCb == NULL) {
        char* err = consume_java_exception(env);
        throw_runtime_exception(env, "java/lang/OutOfMemoryError", err != NULL ? err : "failed to allocate global ref for callback");
        free(err);
        return 0;
    }

    pthread_mutex_lock(&gCallbackMu);
    jobject old = gCallback;
    gCallback = globalCb;
    gVerifyChallengeMid = verifyMid;
    gLoadCredentialsMid = loadMid;
    gClearCredentialsMid = clearMid;
    gSyncCookiesMid = syncMid;
    pthread_mutex_unlock(&gCallbackMu);

    if (old != NULL) {
        (*env)->DeleteGlobalRef(env, old);
    }
    return 1;
}

// --- cgo -> JNI 宿主回调跳板 ---

int missu_jni_has_callback(void) {
    pthread_mutex_lock(&gCallbackMu);
    int has = (gCallback != NULL) ? 1 : 0;
    pthread_mutex_unlock(&gCallbackMu);
    return has;
}

char* missu_cb_verify_challenge(const char* reqJson, char** errOut) {
    if (errOut != NULL) {
        *errOut = NULL;
    }
    int didAttach = 0;
    JNIEnv* env = attach_current_thread(&didAttach);
    if (env == NULL) {
        if (errOut != NULL) {
            *errOut = strdup("jni: failed to attach thread for verifyChallenge");
        }
        return NULL;
    }

    pthread_mutex_lock(&gCallbackMu);
    jobject localCb = (gCallback != NULL) ? (*env)->NewLocalRef(env, gCallback) : NULL;
    jmethodID mid = gVerifyChallengeMid;
    pthread_mutex_unlock(&gCallbackMu);

    if (localCb == NULL || mid == NULL) {
        if (localCb != NULL) {
            (*env)->DeleteLocalRef(env, localCb);
        }
        detach_if_needed(didAttach);
        if (errOut != NULL) {
            *errOut = strdup("jni: callback not registered for verifyChallenge");
        }
        return NULL;
    }

    jstring jReq = utf8_to_jstring(env, reqJson != NULL ? reqJson : "{}");
    if (jReq == NULL) {
        (*env)->DeleteLocalRef(env, localCb);
        detach_if_needed(didAttach);
        if (errOut != NULL) {
            *errOut = strdup("jni: failed to encode challenge request string");
        }
        return NULL;
    }

    jstring jRes = (jstring)(*env)->CallObjectMethod(env, localCb, mid, jReq);
    char* excMsg = consume_java_exception(env);

    (*env)->DeleteLocalRef(env, jReq);
    (*env)->DeleteLocalRef(env, localCb);

    if (excMsg != NULL) {
        if (jRes != NULL) {
            (*env)->DeleteLocalRef(env, jRes);
        }
        detach_if_needed(didAttach);
        if (errOut != NULL) {
            *errOut = excMsg;
        } else {
            free(excMsg);
        }
        return NULL;
    }

    char* result = NULL;
    if (jRes != NULL) {
        result = jstring_to_utf8(env, jRes);
        (*env)->DeleteLocalRef(env, jRes);
    }

    detach_if_needed(didAttach);
    return result;
}

char* missu_cb_load_credentials(char** errOut) {
    if (errOut != NULL) {
        *errOut = NULL;
    }
    int didAttach = 0;
    JNIEnv* env = attach_current_thread(&didAttach);
    if (env == NULL) {
        if (errOut != NULL) {
            *errOut = strdup("jni: failed to attach thread for loadCredentials");
        }
        return NULL;
    }

    pthread_mutex_lock(&gCallbackMu);
    jobject localCb = (gCallback != NULL) ? (*env)->NewLocalRef(env, gCallback) : NULL;
    jmethodID mid = gLoadCredentialsMid;
    pthread_mutex_unlock(&gCallbackMu);

    if (localCb == NULL || mid == NULL) {
        if (localCb != NULL) {
            (*env)->DeleteLocalRef(env, localCb);
        }
        detach_if_needed(didAttach);
        return NULL;
    }

    jstring jRes = (jstring)(*env)->CallObjectMethod(env, localCb, mid);
    char* excMsg = consume_java_exception(env);

    (*env)->DeleteLocalRef(env, localCb);

    if (excMsg != NULL) {
        if (jRes != NULL) {
            (*env)->DeleteLocalRef(env, jRes);
        }
        detach_if_needed(didAttach);
        if (errOut != NULL) {
            *errOut = excMsg;
        } else {
            free(excMsg);
        }
        return NULL;
    }

    char* result = NULL;
    if (jRes != NULL) {
        result = jstring_to_utf8(env, jRes);
        (*env)->DeleteLocalRef(env, jRes);
    }

    detach_if_needed(didAttach);
    return result;
}

char* missu_cb_clear_credentials(void) {
    int didAttach = 0;
    JNIEnv* env = attach_current_thread(&didAttach);
    if (env == NULL) {
        return strdup("jni: failed to attach thread for clearCredentials");
    }

    pthread_mutex_lock(&gCallbackMu);
    jobject localCb = (gCallback != NULL) ? (*env)->NewLocalRef(env, gCallback) : NULL;
    jmethodID mid = gClearCredentialsMid;
    pthread_mutex_unlock(&gCallbackMu);

    if (localCb == NULL || mid == NULL) {
        if (localCb != NULL) {
            (*env)->DeleteLocalRef(env, localCb);
        }
        detach_if_needed(didAttach);
        return NULL;
    }

    (*env)->CallVoidMethod(env, localCb, mid);
    char* excMsg = consume_java_exception(env);

    (*env)->DeleteLocalRef(env, localCb);
    detach_if_needed(didAttach);
    return excMsg;
}

char* missu_cb_sync_cookies(const char* cookiesJson) {
    int didAttach = 0;
    JNIEnv* env = attach_current_thread(&didAttach);
    if (env == NULL) {
        return strdup("jni: failed to attach thread for syncCookiesToWebView");
    }

    pthread_mutex_lock(&gCallbackMu);
    jobject localCb = (gCallback != NULL) ? (*env)->NewLocalRef(env, gCallback) : NULL;
    jmethodID mid = gSyncCookiesMid;
    pthread_mutex_unlock(&gCallbackMu);

    if (localCb == NULL || mid == NULL) {
        if (localCb != NULL) {
            (*env)->DeleteLocalRef(env, localCb);
        }
        detach_if_needed(didAttach);
        return NULL;
    }

    jstring jCookies = utf8_to_jstring(env, cookiesJson != NULL ? cookiesJson : "[]");
    if (jCookies == NULL) {
        (*env)->DeleteLocalRef(env, localCb);
        detach_if_needed(didAttach);
        return strdup("jni: failed to encode cookies string");
    }

    (*env)->CallVoidMethod(env, localCb, mid, jCookies);
    char* excMsg = consume_java_exception(env);

    (*env)->DeleteLocalRef(env, jCookies);
    (*env)->DeleteLocalRef(env, localCb);
    detach_if_needed(didAttach);
    return excMsg;
}

// --- JNI 生命周期与 GoCoreNative 导出函数 ---

JNIEXPORT jint JNICALL JNI_OnLoad(JavaVM* vm, void* reserved) {
    (void)reserved;
    gVM = vm;

    JNIEnv* env = NULL;
    if ((*vm)->GetEnv(vm, (void**)&env, JNI_VERSION_1_6) != JNI_OK || env == NULL) {
        return JNI_ERR;
    }

    jclass strCls = (*env)->FindClass(env, "java/lang/String");
    if (strCls != NULL) {
        gStringClass = (jclass)(*env)->NewGlobalRef(env, strCls);
        (*env)->DeleteLocalRef(env, strCls);
        if (gStringClass != NULL) {
            gStringGetBytesMid = (*env)->GetMethodID(env, gStringClass, "getBytes", "(Ljava/lang/String;)[B");
            gStringInitMid = (*env)->GetMethodID(env, gStringClass, "<init>", "([BLjava/lang/String;)V");
            jstring tmpCharset = (*env)->NewStringUTF(env, "UTF-8");
            if (tmpCharset != NULL) {
                gUtf8Charset = (jstring)(*env)->NewGlobalRef(env, tmpCharset);
                (*env)->DeleteLocalRef(env, tmpCharset);
            }
        }
    }
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
    }

    return JNI_VERSION_1_6;
}

JNIEXPORT jstring JNICALL
Java_app_missu_data_go_GoCoreNative_startCore(JNIEnv* env, jclass clazz, jstring configJson, jobject callback) {
    (void)clazz;
    if (!install_callback_ref(env, callback)) {
        return NULL;
    }

    char* cfgUtf8 = (configJson != NULL) ? jstring_to_utf8(env, configJson) : strdup("{}");
    if (cfgUtf8 == NULL) {
        clear_callback_ref(env);
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", "failed to decode configJson");
        return NULL;
    }

    char* errStr = NULL;
    char* infoJson = missu_start_core(cfgUtf8, &errStr);
    free(cfgUtf8);

    if (infoJson == NULL) {
        clear_callback_ref(env);
        throw_runtime_exception(env, "java/lang/IllegalStateException", errStr != NULL ? errStr : "failed to start go core");
        if (errStr != NULL) {
            missu_free_string(errStr);
        }
        return NULL;
    }
    if (errStr != NULL) {
        missu_free_string(errStr);
    }

    jstring result = utf8_to_jstring(env, infoJson);
    missu_free_string(infoJson);
    if (result == NULL) {
        throw_runtime_exception(env, "java/lang/RuntimeException", "failed to encode startCore result");
    }
    return result;
}

JNIEXPORT void JNICALL
Java_app_missu_data_go_GoCoreNative_stopCore(JNIEnv* env, jclass clazz) {
    (void)clazz;
    missu_stop_core();
    clear_callback_ref(env);
}

JNIEXPORT void JNICALL
Java_app_missu_data_go_GoCoreNative_setContentLanguage(JNIEnv* env, jclass clazz, jstring lang) {
    (void)clazz;
    if (lang == NULL) {
        return;
    }
    char* langUtf8 = jstring_to_utf8(env, lang);
    if (langUtf8 == NULL) {
        return;
    }
    missu_set_content_language(langUtf8);
    free(langUtf8);
}

JNIEXPORT void JNICALL
Java_app_missu_data_go_GoCoreNative_syncCookiesFromWebView(JNIEnv* env, jclass clazz, jstring cookiesJson) {
    (void)clazz;
    if (cookiesJson == NULL) {
        return;
    }
    char* cookiesUtf8 = jstring_to_utf8(env, cookiesJson);
    if (cookiesUtf8 == NULL) {
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", "failed to decode cookiesJson");
        return;
    }

    char* errStr = missu_sync_cookies(cookiesUtf8);
    free(cookiesUtf8);
    if (errStr != NULL) {
        throw_runtime_exception(env, "java/lang/IllegalStateException", errStr);
        missu_free_string(errStr);
    }
}

JNIEXPORT jstring JNICALL
Java_app_missu_data_go_GoCoreNative_exportCookies(JNIEnv* env, jclass clazz, jstring rawUrl) {
    (void)clazz;
    char* urlUtf8 = (rawUrl != NULL) ? jstring_to_utf8(env, rawUrl) : strdup("");
    if (urlUtf8 == NULL) {
        throw_runtime_exception(env, "java/lang/IllegalArgumentException", "failed to decode rawUrl");
        return NULL;
    }

    char* errStr = NULL;
    char* cookiesJson = missu_export_cookies(urlUtf8, &errStr);
    free(urlUtf8);

    if (cookiesJson == NULL) {
        throw_runtime_exception(env, "java/lang/IllegalStateException", errStr != NULL ? errStr : "failed to export cookies");
        if (errStr != NULL) {
            missu_free_string(errStr);
        }
        return NULL;
    }
    if (errStr != NULL) {
        missu_free_string(errStr);
    }

    jstring result = utf8_to_jstring(env, cookiesJson);
    missu_free_string(cookiesJson);
    if (result == NULL) {
        throw_runtime_exception(env, "java/lang/RuntimeException", "failed to encode exported cookies");
    }
    return result;
}

#endif
