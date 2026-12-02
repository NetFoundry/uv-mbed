// Copyright (c) 2026. NetFoundry Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
//
// You may obtain a copy of the License at
// https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

#ifndef TLSUV_BORINGSSL_CA_DIR_H
#define TLSUV_BORINGSSL_CA_DIR_H

#include <openssl/x509.h>
#include <stddef.h>
#include <sys/stat.h>
#ifndef _WIN32
#include <unistd.h>
#endif

// Internal, not part of the public API.
//
// Makes `store` look up trusted CAs in `dir`, a directory of PEM files named
// <subject hash>.<n> (the layout of OpenSSL's c_rehash and of Android's
// /etc/security/cacerts). Both the current and the legacy (MD5) subject hash
// names are found. The directory is read lazily, during verification, so one
// that does not exist is not an error here.
//
// Calling it again with the same store and directory is harmless.
//
// returns 0 on success, -1 on a NULL argument or if the lookup cannot be set up
int tlsuv__add_ca_dir(X509_STORE* store, const char* dir);

// The two helpers below are static inline so that the OpenSSL backend, which does not compile
// this directory, can include this header on Android and use them too.

// `preferred` if it is a directory that can be read, otherwise `fallback`.
static inline const char* tlsuv__readable_dir_or(const char* preferred, const char* fallback) {
    struct stat st;
    if (preferred != NULL && stat(preferred, &st) == 0 && (st.st_mode & S_IFMT) == S_IFDIR
#ifndef _WIN32
        && access(preferred, R_OK | X_OK) == 0
#endif
    ) {
        return preferred;
    }
    return fallback;
}

// The directory to load Android's system CAs from: the Conscrypt APEX one
// (/apex/com.android.conscrypt/cacerts) when the device has it, since root CA updates go there
// from Android 14 on, otherwise /etc/security/cacerts. Never both: a root removed by an update
// would stay trusted. The result is a string literal.
static inline const char* tlsuv__android_ca_dir(void) {
    return tlsuv__readable_dir_or("/apex/com.android.conscrypt/cacerts", "/etc/security/cacerts");
}

#endif // TLSUV_BORINGSSL_CA_DIR_H
