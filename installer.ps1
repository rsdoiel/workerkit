#!/usr/bin/env pwsh
# Written for workerkit, from a start made by CMTools, and kept by hand.
# "make installers" sets VERSION. Not tested on Windows.

#
# Set the package name and version to install
#
param(
  [Parameter()]
  [String]$VERSION = "0.0.0"
)
[String]$PKG_VERSION = [Environment]::GetEnvironmentVariable("PKG_VERSION")
if ($PKG_VERSION) {
	$VERSION = "${PKG_VERSION}"
	Write-Output "Using '${PKG_VERSION}' for version value '${VERSION}'"
}

$PACKAGE = "workerkit"
$GIT_GROUP = "rsdoiel"
$RELEASE = "https://github.com/${GIT_GROUP}/${PACKAGE}/releases/tag/v${VERSION}"
$SYSTEM_TYPE = Get-ComputerInfo -Property CsSystemType
if ($SYSTEM_TYPE.CsSystemType.Contains("ARM64")) {
    $MACHINE = "arm64"
} else {
    $MACHINE = "x86_64"
}

Write-Output "Using release ${RELEASE}"

# FIGURE OUT Install directory
$BIN_DIR = "${Home}\bin"
Write-Output "${PACKAGE} v${VERSION} will be installed in ${BIN_DIR}"

#
# Figure out what the zip file is named
#
$ZIPFILE = "${PACKAGE}-v${VERSION}-Windows-${MACHINE}.zip"
$CHECKSUM_FILE = "${PACKAGE}-v${VERSION}-checksums.txt"
Write-Output "Fetching Zipfile ${ZIPFILE}"

#
# Check to see if this zip file has been downloaded.
#
$DOWNLOAD_URL = "https://github.com/${GIT_GROUP}/${PACKAGE}/releases/download/v${VERSION}/${ZIPFILE}"
Write-Output "Download URL ${DOWNLOAD_URL}"

if (!(Test-Path $BIN_DIR)) {
  New-Item $BIN_DIR -ItemType Directory | Out-Null
}
curl.exe -fLo "${ZIPFILE}" "${DOWNLOAD_URL}"
if (!(Test-Path $ZIPFILE)) {
    Write-Output "Failed to download ${ZIPFILE} from ${DOWNLOAD_URL}"
} else {
    # Verify checksum
    $CHECKSUM_URL = "https://github.com/${GIT_GROUP}/${PACKAGE}/releases/download/v${VERSION}/${CHECKSUM_FILE}"
    try {
        curl.exe -fLo "${CHECKSUM_FILE}" "${CHECKSUM_URL}"
        if (Test-Path $CHECKSUM_FILE) {
            $expectedLine = Get-Content $CHECKSUM_FILE | Where-Object { $_ -match [regex]::Escape($ZIPFILE) }
            if ($expectedLine) {
                $expectedHash = ($expectedLine -split '\s+')[0].ToLower()
                $actualHash = (Get-FileHash -Path $ZIPFILE -Algorithm SHA256).Hash.ToLower()
                if ($expectedHash -eq $actualHash) {
                    Write-Output "Checksum verified: ${ZIPFILE}"
                } else {
                    Write-Warning "Checksum mismatch for ${ZIPFILE}"
                    Write-Warning "  Expected: ${expectedHash}"
                    Write-Warning "  Actual:   ${actualHash}"
                    Write-Warning "  Nothing was installed. Delete ${ZIPFILE} and try again."
                    return
                }
            } else {
                Write-Warning "${ZIPFILE} not found in checksum file, skipping verification"
            }
            Remove-Item $CHECKSUM_FILE -ErrorAction SilentlyContinue
        }
    } catch {
        Write-Warning "Could not download ${CHECKSUM_FILE}, skipping verification"
    }
    # Only the program and its manual pages are copied out of the archive.
    $unpacked = Join-Path ([System.IO.Path]::GetTempPath()) "${PACKAGE}-$([guid]::NewGuid())"
    Expand-Archive -Force -Path "${ZIPFILE}" -DestinationPath $unpacked
    Copy-Item -Force -Path (Join-Path $unpacked "bin" "*") -Destination $BIN_DIR
    $MAN_DIR = Join-Path $Home "man" "man1"
    New-Item $MAN_DIR -ItemType Directory -Force | Out-Null
    Copy-Item -Force -Path (Join-Path $unpacked "man" "man1" "*") -Destination $MAN_DIR
    Remove-Item -Recurse -Force $unpacked

    #Remove-Item $ZIPFILE

    $User = [System.EnvironmentVariableTarget]::User
    $Path = [System.Environment]::GetEnvironmentVariable('Path', $User)
    if (!(";${Path};".ToLower() -like "*;${BIN_DIR};*".ToLower())) {
        [System.Environment]::SetEnvironmentVariable('Path', "${Path};${BIN_DIR}", $User)
        $Env:Path += ";${BIN_DIR}"
    }
    Write-Output "${PACKAGE} was installed successfully to ${BIN_DIR}"
	Write-Output "If you get a security warning on Windows or macOS please see INSTALL_NOTES_Windows.md or INSTALL_NOTES_macOS.md"
}
