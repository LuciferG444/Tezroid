#!/bin/bash
# run.sh <sdk> : runs the app's Java part in Robolectric with the real engine (host build)
set -e; cd /home/claude/robo; J=/home/claude/kit/android.jar; S=/home/claude/tezroid/source
rm -rf cls/app cls/gen; mkdir -p cls/app/com/android/tools cls/gen /tmp/rb
aapt2 compile --dir $S/android/res -o /tmp/rb/res.zip; aapt2 link -I $J --manifest $S/android/AndroidManifest.xml --java cls/gen -o /tmp/rb/res.apk --min-sdk-version 26 --target-sdk-version 35 --version-name 1.0.0 --version-code 10000 /tmp/rb/res.zip
sed 's/android:versionName="[^"]*"//;s/<manifest /<manifest android:versionName="1.0.0" android:versionCode="10000" /;s#<application #<uses-sdk android:minSdkVersion="26" android:targetSdkVersion="35"/><application #' $S/android/AndroidManifest.xml > /tmp/rb/AndroidManifest.xml
printf 'android_merged_manifest=/tmp/rb/AndroidManifest.xml\nandroid_resource_apk=/tmp/rb/res.apk\nandroid_custom_package=com.luciferg444.tezroid\n' > cls/app/com/android/tools/test_config.properties
CP="cls/app:cls/stub:$(ls lib/*.jar | tr '\n' ':')"
javac -nowarn --release 17 -cp "$CP:$J" -d cls/app $(find $S/android/java cls/gen t -name '*.java') 2>&1 | grep -v "Picked\|^Note" || true
LC_ALL=C.UTF-8 timeout 110 java -Drobolectric.offline=true -Drobolectric.dependency.dir=/home/claude/robo/sdk -Drobolectric.usePreinstrumentedJars=false -cp "$CP:$J" org.junit.runner.JUnitCore com.luciferg444.tezroid.AppTest 2>&1 | grep -v "Picked\|sun.reflect\|junit.runner\|java.base"
