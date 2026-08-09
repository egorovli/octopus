# Additional certificate-chain material

The Octopus API server currently presents its leaf certificate and root certificate but omits the issuing intermediate. Minimal Linux clients therefore cannot build a verified chain even though browsers and macOS may recover the intermediate automatically.

`certum-dv-tls-g2-r39-ca.pem` is the missing public intermediate, downloaded from the [official Certum CA repository](https://repository.certum.pl/certumdvtlsg2r39ca.pem). Its expected SHA-256 fingerprint is:

```text
83:C0:A5:A7:68:44:C8:40:DF:AF:82:0F:FD:02:AD:F6:57:3A:26:82:3E:F6:AF:75:8A:33:84:A0:AC:04:40:83
```

The Docker build appends this intermediate to the normal distroless CA bundle. TLS hostname, validity, and chain verification remain enabled; the collector does not use `InsecureSkipVerify` or pin the server's leaf certificate.
