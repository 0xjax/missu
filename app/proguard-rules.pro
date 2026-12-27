# Project-specific R8 rules. Library consumer rules cover OkHttp, Coil and Media3.

# Go 核心引擎 JNI 入口与宿主回调：方法名与签名由 bridge-android/jni_bridge.c 反射查找，禁止 R8 混淆或裁剪。
-keep class app.missu.data.go.GoCoreNative { *; }
-keep interface app.missu.data.go.GoCoreCallback { *; }
-keep class * implements app.missu.data.go.GoCoreCallback { *; }
