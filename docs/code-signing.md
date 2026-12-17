# Code signing

Unsigned, RD.exe makes Windows show "Windows protected your PC" (SmartScreen)
when someone runs it from a download, and some antivirus products are
quicker to quarantine it. A code-signing certificate fixes the name shown
("Verified publisher: <your company>") and lets SmartScreen build a
reputation for your releases.

The Windows build signs `RD.exe` and every `.dll` in the package when signing
is set up, and stays unsigned (as before) when it is not. The build log's
**Check signature** step says which it was. The auto-update and installer do
not change: a signed build is installed exactly like an unsigned one.

## Option 1: Azure Artifact Signing (recommended)

Microsoft's signing service (formerly Trusted Signing). The certificate lives
in Azure, so there is no USB token and nothing to renew by hand, and it costs
a small monthly fee (Basic plan; see the Azure pricing page).

Who can get it: for public trust, organisations in the EU (and the US,
Canada, UK and a few other countries) that are a legal business with a
verifiable tax history of **three years or more**. Individual developers
outside the US and Canada cannot. Check the current rules in Microsoft's
quickstart before you start: identity validation allows only a few attempts.

1. In the Azure portal, create a resource group and an **Artifact Signing
   account** (region e.g. West Europe). Note its **endpoint**, e.g.
   `https://weu.codesigning.azure.net/`.
2. In the account, **Identity validation → New → Public**: your company's
   legal name exactly as in the CVR register, address, and an email on your
   company domain. Wait for **Completed** (hours to days).
3. **Certificate profiles → Create → Public Trust**, using that validation.
   Note the profile name.
4. **Microsoft Entra ID → App registrations → New registration**, name
   `rd-signing`. Under **Certificates & secrets**, create a client secret.
   Note the tenant ID, the application (client) ID and the secret.
5. In the signing account, **Access control (IAM) → Add role assignment →
   Artifact Signing Certificate Profile Signer** for `rd-signing`.
6. In GitHub, **zeonos/rd → Settings → Secrets and variables → Actions**:

   | Kind | Name | Value |
   | --- | --- | --- |
   | Secret | `AZURE_TENANT_ID` | tenant ID |
   | Secret | `AZURE_CLIENT_ID` | application (client) ID |
   | Secret | `AZURE_CLIENT_SECRET` | the client secret |
   | Variable | `AZURE_SIGNING_ENDPOINT` | the endpoint from step 1 |
   | Variable | `AZURE_SIGNING_ACCOUNT` | the signing account name |
   | Variable | `AZURE_SIGNING_PROFILE` | the certificate profile name |

7. Run **Build Windows client** again. The **Check signature** step should
   print your company name. Upload the new zip under **Updates** in the
   console as usual.

Client secrets expire (at most two years): add a new one and update
`AZURE_CLIENT_SECRET` before then.

## Option 2: a certificate file (.pfx)

For a certificate you already have as a `.pfx` file. Publicly trusted
certificates bought since June 2023 are issued on a hardware token or a cloud
HSM and cannot be exported to a file, so this is mainly for older
certificates or one from your own internal CA.

1. Encode the file: `[Convert]::ToBase64String([IO.File]::ReadAllBytes("cert.pfx")) | Set-Clipboard`
2. Add the secrets `WINDOWS_SIGNING_PFX` (the base64 text) and
   `WINDOWS_SIGNING_PFX_PASSWORD`. Leave `AZURE_SIGNING_ACCOUNT` unset.

A certificate from your own CA only helps on PCs that trust that CA (for
example through Group Policy); it does not remove the SmartScreen warning on
other machines.

## What to expect from SmartScreen

A valid signature removes "Unknown publisher" at once. The SmartScreen
warning itself goes away when the signed files have built up reputation
(downloads without reports), which for a new certificate can take some days
to a few weeks. On PCs that RD installs and updates itself, the files arrive
through the RD service, not a browser download, so SmartScreen does not
check them at all.
