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

#endif // TLSUV_BORINGSSL_CA_DIR_H
