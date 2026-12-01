#!/bin/bash
# CMAKE_CROSSCOMPILING_EMULATOR for the Android emulator, the counterpart of
# `xcrun simctl spawn booted` in the iOS simulator preset: ctest runs every test command as
#
#     adb-run.sh <all_tests on the host> <catch2 arguments...>
#
# The binary is pushed to the device and run there, the JUnit report is pulled back to the host
# path ctest was given, and the exit status is the test's. Unlike the iOS simulator, the emulator
# shares neither the host's filesystem nor its network: ci-test.sh pushes the test certificates
# and the C++ runtime and sets up `adb reverse` for the test server before ctest starts.
#
# TLSUV_TEST_LOG is forwarded to the device when set. ANDROID_SERIAL selects the device.
set -eu

ADB=${ADB:-adb}
DEV_DIR=/data/local/tmp/tlsuv

bin=$1
shift

# the report is written on the device first: a host path means nothing there
report_host=
report_dev=
args=()
for arg in "$@"; do
    case $arg in
        junit::out=*)
            report_host=${arg#junit::out=}
            report_dev=$DEV_DIR/$(basename "$report_host")
            arg=junit::out=$report_dev
            ;;
    esac
    args+=("$arg")
done

"$ADB" push "$bin" "$DEV_DIR/all_tests" > /dev/null

# adb joins the arguments into one string for the device shell: quote each one, Catch2 tag
# expressions and test names contain spaces, '[', ']' and '~'
cmd="export LD_LIBRARY_PATH=$DEV_DIR TMPDIR=/data/local/tmp"
if [ -n "${TLSUV_TEST_LOG:-}" ]; then
    cmd="$cmd TLSUV_TEST_LOG=$(printf '%q' "$TLSUV_TEST_LOG")"
fi
if [ -n "$report_dev" ]; then
    cmd="$cmd; rm -f $(printf '%q' "$report_dev")"
fi
cmd="$cmd; cd $DEV_DIR && chmod 755 ./all_tests && exec ./all_tests"
for arg in ${args[@]+"${args[@]}"}; do
    cmd="$cmd $(printf '%q' "$arg")"
done

rc=0
"$ADB" shell "$cmd" || rc=$?

if [ -n "$report_host" ]; then
    "$ADB" pull "$report_dev" "$report_host" > /dev/null || echo "adb-run: no report at $report_dev" >&2
fi
exit "$rc"
