#!/bin/bash
set -eu
sdk=${ANDROID_HOME:-$HOME/Android/Sdk}
ndk=${ANDROID_NDK_HOME:-$sdk/ndk/28.2.13676358}
export CC="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android31-clang"
export CGO_ENABLED=1 GOOS=android GOARCH=arm64
mkdir -p build/native/arm64-v8a
go build -buildvcs=false -mod=mod -tags "${1:-}" -buildmode=c-shared -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" -o build/native/arm64-v8a/libproxy.so ./cmd/native
