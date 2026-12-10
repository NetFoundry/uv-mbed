#!/bin/bash
# Runs the tlsuv tests on an Android emulator or device through ctest.
#
# Needs, besides the attached device:
#   - the tests built in $BUILD_DIR (default: build, relative to the repository root) with the
#     x64-android preset, or any Android build configured with
#     -DCMAKE_CROSSCOMPILING_EMULATOR=<repository>/.github/android/adb-run.sh and
#     -DTLSUV_TEST_CERTS_DIR=/data/local/tmp/tlsuv/certs
#   - ANDROID_NDK_HOME (the C++ runtime comes from it)
#   - CTest manages the Go test server on the host; this script sets up adb reverse before ctest starts it
set -eu

cd "$(dirname "$0")/../.."
ADB=${ADB:-adb}
BUILD_DIR=${BUILD_DIR:-build}
DEV_DIR=/data/local/tmp/tlsuv

"$ADB" wait-for-device
booted=
for _ in $(seq 1 90); do
    if [ "$("$ADB" shell getprop sys.boot_completed | tr -d '\r')" = 1 ]; then
        booted=yes
        break
    fi
    sleep 2
done
[ -n "$booted" ] || { echo "ci-test: the device did not finish booting" >&2; exit 1; }

"$ADB" shell "mkdir -p $DEV_DIR"
"$ADB" push tests/certs "$DEV_DIR/" > /dev/null

abi=$("$ADB" shell getprop ro.product.cpu.abi | tr -d '\r')
case $abi in
    x86_64) triple=x86_64-linux-android ;;
    arm64-v8a) triple=aarch64-linux-android ;;
    *) echo "ci-test: unsupported device ABI $abi" >&2; exit 1 ;;
esac
ndk=${ANDROID_NDK_HOME:?ANDROID_NDK_HOME is not set}
libcxx=$(find "$ndk/toolchains/llvm/prebuilt" -path "*/sysroot/usr/lib/$triple/libc++_shared.so" | head -n 1)
[ -n "$libcxx" ] || { echo "ci-test: libc++_shared.so for $triple not found in $ndk" >&2; exit 1; }
"$ADB" push "$libcxx" "$DEV_DIR/" > /dev/null

# the tests reach the host's test server as localhost
for port in 8080 8443 9443 7443 13128; do
    "$ADB" reverse "tcp:$port" "tcp:$port" > /dev/null
done

# extra arguments go to ctest, e.g. `-R engine_tests`
exec ctest --test-dir "$BUILD_DIR" --output-on-failure --no-compress-output -T test "$@"
