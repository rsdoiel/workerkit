#!/bin/sh
# Written for workerkit, from a start made by CMTools, and kept by hand.
# "make installers" sets VERSION.

set -u

#
# Set the package name and version to install
#
PACKAGE="workerkit"
VERSION="0.0.0"
GIT_GROUP="rsdoiel"
RELEASE="https://github.com/$GIT_GROUP/$PACKAGE/releases/tag/v$VERSION"
if [ "${PKG_VERSION:-}" != "" ]; then
   VERSION="${PKG_VERSION}"
   echo "${PKG_VERSION} used for version v${VERSION}"
fi

#
# Get the name of this script.
#
INSTALLER="$(basename "$0")"

#
# Figure out what the zip file is named
#
OS_NAME="$(uname)"
MACHINE="$(uname -m)"
case "$OS_NAME" in
   Darwin)
   OS_NAME="macOS"
   ;;
   GNU/Linux)
   OS_NAME="Linux"
   ;;
esac

if [ "${1:-}" != "" ]; then
   VERSION="$1"
   echo "Version set to v${VERSION}"
fi

ZIPFILE="$PACKAGE-v$VERSION-$OS_NAME-$MACHINE.zip"
CHECKSUM_FILE="$PACKAGE-v$VERSION-checksums.txt"

#
# Check to see if this zip file has been downloaded.
#
mkdir -p "$HOME/Downloads" || exit 1
DOWNLOAD_URL="https://github.com/$GIT_GROUP/$PACKAGE/releases/download/v$VERSION/$ZIPFILE"
# Download beside the archive, so that a failure leaves one already there alone.
if curl -fL -o "$HOME/Downloads/$ZIPFILE.part" "$DOWNLOAD_URL"; then
	mv "$HOME/Downloads/$ZIPFILE.part" "$HOME/Downloads/$ZIPFILE" || exit 1
	cat <<EOT

  Retrieved $DOWNLOAD_URL
  Saved as $HOME/Downloads/$ZIPFILE

EOT
else
	rm -f "$HOME/Downloads/$ZIPFILE.part"
	echo "Curl failed to get $DOWNLOAD_URL"
fi

if [ ! -f "$HOME/Downloads/$ZIPFILE" ]; then
	cat <<EOT

  To install $PACKAGE you need to download

    $ZIPFILE

  from

    $RELEASE

  You can do that with your web browser. After
  that you should be able to re-run $INSTALLER

EOT
	exit 1
fi

#
# Verify checksum if tools are available
#
CHECKSUM_URL="https://github.com/$GIT_GROUP/$PACKAGE/releases/download/v$VERSION/$CHECKSUM_FILE"
if command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1; then
    if curl -fsL -o "$HOME/Downloads/$CHECKSUM_FILE" "$CHECKSUM_URL"; then
        EXPECTED=$(awk -v name="$ZIPFILE" '$2 == name {print $1}' "$HOME/Downloads/$CHECKSUM_FILE")
        if command -v sha256sum >/dev/null 2>&1; then
            ACTUAL=$(sha256sum "$HOME/Downloads/$ZIPFILE" | awk '{print $1}')
        else
            ACTUAL=$(shasum -a 256 "$HOME/Downloads/$ZIPFILE" | awk '{print $1}')
        fi
        if [ -z "$EXPECTED" ]; then
            echo "WARNING: $ZIPFILE not found in checksum file, skipping verification"
        elif [ "$EXPECTED" = "$ACTUAL" ]; then
            echo "Checksum verified: $ZIPFILE"
        else
            echo "ERROR: Checksum mismatch for $ZIPFILE"
            echo "  Expected: $EXPECTED"
            echo "  Actual:   $ACTUAL"
            echo "  Nothing was installed. Delete $HOME/Downloads/$ZIPFILE and try again."
            exit 1
        fi
    else
        echo "WARNING: Could not download $CHECKSUM_FILE, skipping verification"
    fi
fi

START="$(pwd)"
rm -rf "$HOME/.workerkit/installer"
mkdir -p "$HOME/.$PACKAGE/installer"
cd "$HOME/.$PACKAGE/installer" || exit 1
unzip -o "$HOME/Downloads/$ZIPFILE" "bin/*" "man/*" || exit 1

#
# Copy the application into place
#
mkdir -p "$HOME/bin"
EXPLAIN_OS_POLICY="no"
find bin -type f >.binfiles.tmp
while read -r APP; do
	V=$("./$APP" --version) || V=""
	if [ "$V" = ""  ]; then
		EXPLAIN_OS_POLICY="yes"
	fi
	mv "$APP" "$HOME/bin/" || exit 1
done <.binfiles.tmp
rm .binfiles.tmp

#
# Make sure $HOME/bin is in the path
#
case :$PATH: in
	*:$HOME/bin:*)
	;;
	*)
	# shellcheck disable=SC2016
	echo 'export PATH="$HOME/bin:$PATH"' >>"$HOME/.bashrc"
	# shellcheck disable=SC2016
	echo 'export PATH="$HOME/bin:$PATH"' >>"$HOME/.zshrc"
    ;;
esac

# shellcheck disable=SC2031
if [ "$EXPLAIN_OS_POLICY" = "yes" ]; then
	cat <<EOT

  You need to take additional steps to complete installation.

  Your operating system security policies needs to "allow"
  running programs from $PACKAGE.

  Example: on macOS you can type open the programs in finder.

      open $HOME/bin

  Find the program(s) and right click on the program(s)
  installed to enable them to run.

  More information about security policies see INSTALL_NOTES_macOS.md

EOT

fi

#
# Copy the manual pages into place
#
EXPLAIN_MAN_PATH="no"
for SECTION in 1 2 3 4 5 6 7; do
    if [ -d "man/man${SECTION}" ]; then
        EXPLAIN_MAN_PATH="yes"
        mkdir -p "$HOME/man/man${SECTION}"
        find "man/man${SECTION}" -type f | while read -r MAN; do
            cp -v "$MAN" "$HOME/man/man${SECTION}/"
        done
    fi
done

if [ "$EXPLAIN_MAN_PATH" = "yes" ]; then
  cat <<EOT
  The man pages have been installed at '$HOME/man'. You
  need to have that location in your MANPATH for man to
  find the pages. E.g. For the Bash shell add the
  following to your '$HOME/.bashrc' file.

      export MANPATH="$HOME/man:\$MANPATH"

EOT

fi

rm -fR "$HOME/.$PACKAGE/installer"
cd "$START" || exit 1

