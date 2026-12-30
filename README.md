# Tezroid

Tezroid is a free, open-source EPUB reader for Android, made for novels. It opens EPUB and PDF books, finds the ones on your phone, gets novels from a link, fixes wrong names across a whole novel, translates chapters with AI, reads aloud, and has a place to write your own novels.

**Download:** [Tezroid.apk](https://github.com/LuciferG444/Tezroid/raw/main/download/Tezroid.apk), version 1.4.0, for Android 8 or newer, on 64-bit ARM phones and tablets.

This is the Android edition of [Tez Reader](https://github.com/LuciferG444/Tez-Reader), laid out for a phone.

![The page of a novel, reading, and the text settings](docs/reading.jpg)

## Install

1. Open the download link on your phone, then open the file.
2. If Android asks, allow your browser to install unknown apps, go back and tap **Install**.
3. Play Protect may say that it does not know the app. Choose **Install anyway**.

A newer version installs over the old one and keeps your library.

## Features

- **Scan the phone** for EPUB and PDF files, and choose which ones go in your library. Files that are already there, second copies and damaged files are marked.
- Read by scrolling or in pages, with eight fonts and your own size, spacing and colors. Blue, green or red, from light to black.
- Novels **from a link**, with new chapters added later.
- **Update novel**: give an incomplete novel a newer file or a link, and the chapters it does not have are added in the right place. Its page tells you which chapters are missing. Your reading place, notes, name fixes and translations stay, and an update from a file can be undone.
- **Paste chapters** that you copied. Each goes to its place by its number, and the app asks for the next missing one. You can also replace the text of a chapter.
- **Fonts**: eight free reading fonts, one of them for Hindi, the fonts of the phone, or a font file of your own, with size, thickness, spacing, indent and alignment.
- Chapters that a website made **bold** by mistake are shown normally, and you can make selected words bold or italic.
- **Refine**: finds the chapters of a novel that is all in one piece, and starts each on a page of its own.
- **Help** with steps and pictures for every feature.
- Search, bookmarks and notes.
- **Fix a name or word** in one novel or in all of them, and remove watermarks.
- **Translate** with AI, smooth out a rough translation, and remove a translation again.
- The **narrator** uses the voices of your phone, and goes on while the screen is off.
- Reading status, ratings, collections, covers and pictures.
- **Be a Writer**: your own novels, with a contents page, characters, notes, a name generator and an AI editor.
- **Export** to EPUB, and a backup of the whole library in one file.

![Scanning the phone for books](docs/scan.jpg)

![Writing a novel, its contents page, and the colors](docs/writing.jpg)

## AI tools

| Tool | What it needs |
| --- | --- |
| Any chat app | Nothing. Copy the text out and paste the reply back |
| Ollama, LM Studio | A model running on your PC, on the same Wi-Fi |
| Claude, OpenAI or Gemini API | Your own API key, billed per use |

## Your files and privacy

- Books, notes and settings stay on the phone. Text is sent out only when you use an online AI tool, and then only the part you chose, with the names collected for that novel.
- The scan needs Android's permission for all files. The app asks only when you use the scan, looks only for books, and changes nothing. Without it, you can still choose files yourself.
- API keys are stored encrypted with Android's key store.
- Android deletes the library when the app is uninstalled. Save a backup first, in Settings.

## Known limits

- The Android part has been tested in a simulated Android 8, 10, 14 and 15, and the screens in a browser of phone size. Reports from real phones are welcome.
- Scanned PDFs are pictures of pages. Translation, word fixes and the narrator need real text.
- Novels from a link do not work on sites that need a sign-in or check for a real browser.

## Build it yourself

On Ubuntu, with Go 1.27:

```
sudo apt install openjdk-21-jdk-headless aapt dalvik-exchange zipalign apksigner zip
KIT=/folder/with/android.jar KEY=/path/to/your-key.p12 PASS=/path/to/password.txt ./build.sh Tezroid.apk
```

`android.jar` is an Android 14 platform file. `org.robolectric:android-all:14-robolectric-10818077` from Maven Central works. The key needs the alias `tezroid`. Android installs an update only if it is signed with the same key as before.

Run the tests with `go test ./...`. The tests of the screens and of the Android part are in `checks/`.

## How the code is organized

| Folder | What it does |
| --- | --- |
| `android/` | The Android app: window, voices, notifications, files and the scan |
| `frontend/` | The screens |
| `main.go`, `dns.go`, `server/` | The engine that the app starts on the phone, open only to the app |
| `epub/`, `pdf/`, `rules/` | Open books, turn PDFs into text, replace words |
| `ai/`, `art/`, `cast/`, `voice/` | AI tools, pictures, and who speaks each line |
| `web/`, `store/`, `write/` | Novels from websites, the library, and your own novels |

## License

MIT, see [LICENSE](LICENSE). Third-party licenses are in [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt).
