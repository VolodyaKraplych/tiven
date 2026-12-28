cmake_minimum_required(VERSION 3.22.1)
# Native Android backend sources live in pkg/render/csrc/android/ (compiled via Go CGO entrypoints in cmd/android and pkg/render/cgo_android.c).
project(tiven_jni C)

add_library(native_app_glue STATIC
    ${ANDROID_NDK}/sources/android/native_app_glue/android_native_app_glue.c)
target_include_directories(native_app_glue PUBLIC
    ${ANDROID_NDK}/sources/android/native_app_glue)

add_library(tiven_go SHARED IMPORTED)
set_target_properties(tiven_go PROPERTIES
    IMPORTED_LOCATION ${CMAKE_CURRENT_SOURCE_DIR}/../jniLibs/${ANDROID_ABI}/libtiven_go.so)

add_library(tiven_jni SHARED android_main.c)
set(CMAKE_SHARED_LINKER_FLAGS "${CMAKE_SHARED_LINKER_FLAGS} -u ANativeActivity_onCreate")

target_link_libraries(tiven_jni
    native_app_glue
    tiven_go
    android
    log
    m)
