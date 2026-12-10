Running TLSUV tests
-------
A working Go installation is required. CTest automatically starts the test server for suites that need it and stops it afterwards. The server opens the following endpoints:

| port | description                                              |
|------|----------------------------------------------------------|
| 8080 | HTTP test endpoint (httpbin API)                         |
| 8443 | HTTPS test endpoint (httpbin API)                        |
| 9443 | client auth endpoint: checks supplied client certificate |
| 7443 | TLS echo server                                          |
| 13128 | HTTP proxy                                              |

Build and run the tests:
```console
cmake --build build --target all_tests
ctest --test-dir build --output-on-failure
```

To run the server in the foreground for manual testing:
```console
cmake --build build --target test-server
```
