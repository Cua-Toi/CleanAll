# winget

After a release is public, create the manifest with Microsoft's tool, which downloads the file and fills in the checksum:

```
wingetcreate new https://github.com/Cua-Toi/CleanAll/releases/download/v1.3.0/CleanAll-1.3.0-windows-x64.exe
```

Use installer type `portable`, command `CleanAll`, scope `user`, architecture `x64`, licence `MIT`, minimum OS version `10.0.17763.0` and package dependency `Microsoft.EdgeWebView2Runtime`. For later versions use `wingetcreate update`.
