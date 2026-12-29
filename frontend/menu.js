'use strict'
/* File, Settings and Help, the same on every screen. */
const GUIDE = [
  ['Find the books on your phone', 'Tap Add, then Scan the phone for books. Tezroid lists the EPUB and PDF files in the storage and on an SD card, and you choose which ones go in your library.'],
  ['Open a novel', 'Tap Add, then Open a file. EPUB, PDF and ZIP files work. You can also share a book to Tezroid from another app. The library keeps its own copy, so the file you opened is never changed.'],
  ['Read', 'Tap the middle of the page for chapters, narrator, AI, notes and text settings, and tap again to hide them. In pages mode, swipe, or tap the left or right side.'],
  ['Get a novel from a website', "Tap Add, then Novel from a link, and paste the address of the novel's page. In your browser you can also share the page to Tezroid. The chapters are fetched one by one and made into a book. When new ones come out, they are added without touching your place, notes or changes. Only chapters that anyone can open are fetched."],
  ['Update novel', 'For a novel that is not complete. Open its page and tap Update, or hold its cover in the library and choose Update novel. Give it a newer file, or a link to a website that has more chapters. You see which chapters are new before anything is added. They go to their right place, also in the middle, and your reading place, notes, name fixes and translations stay. If an update from a file was wrong, Put the old version back undoes it.'],
  ['Refine', 'For book files that were made badly. It finds the chapters when the file has no table of contents, and lets you rename, add or remove lines in that list. You can also change the title, author, cover and summary there, or let AI write the summary. The text of the novel stays the same.'],
  ['Edit details', 'Your own things about a novel: status, stars, collections and a note. The status follows your reading until you choose one.'],
  ['Collections', 'Groups of novels in the library, such as Favorites. Tap + Collection at the top of the library, and put a novel in it with Edit details. A novel can be in more than one.'],
  ['Remove watermarks', 'Takes out lines that websites put between the text, such as “Read this on …”. It looks for lines that repeat, and shows what it will remove first. You can also select such a line while you read and choose Remove. You can undo it.'],
  ['Names and word fixes', 'Hold a wrong word or name in the text and choose Fix word. It then changes everywhere in this novel, or in all of them. Names and words, under the three dots at the top, lists every fix, and AI translations use the names you chose.'],
  ['Translate and edit with AI', 'Tap AI, choose your tool and what you want: translate, improve or fix the text. It can work on a selected part, a chapter or the whole novel. The text from before is kept, so you can always go back to it.'],
  ['Original and Translated', 'These buttons at the top switch between the text of the file and your translated or edited text. The chapter names and the narrator change with it.'],
  ['Remove translation', 'Takes a translation out of one chapter, some chapters or the whole novel. The changes you typed yourself stay, and you can put the translation back.'],
  ['Narrator', "Tap Listen to have the novel read aloud, also while the screen is off. It reads the text on the page, original or translated, with the voices of your phone. In Voices you choose the narrator, and a voice for each character. You can pause it from the notification or your headphones."],
  ['Notes and bookmarks', 'The bookmark sign at the top keeps a place. For a note, hold a word, stretch the selection and choose Note. The words stay marked, and a tap shows your note. A note can also belong to a whole chapter. Notes, at the bottom, lists them all.'],
  ['Pictures', 'Lets AI draw a scene or a character. Select a part of the text and choose Picture, or open Pictures under the three dots. Keep the ones you like, and they show in the chapter. You can add your own pictures too.'],
  ['Cover', 'Gives a novel a new cover. Use your own picture, or let AI make one. Hold the novel in the library and choose Cover.'],
  ['Export', 'Makes a new EPUB with your changes, translation, name fixes and pictures in it. You can save it to the phone or share it.'],
  ['Be a Writer', 'A place to write your own novels. Tap Write at the bottom of the library. It has a library of its own with a status for each novel, a contents page, footnotes, notes about characters, a name generator, pictures, and an AI editor whose changes you accept or refuse one by one. Everything is saved while you type.'],
  ['Look of the page', 'Text, at the bottom while you read, changes the letters, their size, the colors of the page and text, and whether you scroll or turn pages. Theme, in Settings, changes the color of the whole app, light or dark.'],
  ['Back up and restore', 'Android deletes the library if you uninstall the app. In Settings, Back up and restore saves everything in one file. It also brings the library over from your PC.']
]
const guideBox = () => {
  const list = h('div', { className: 'guide' }); const draw = q => { const l = GUIDE.filter(x => !q || x.join(' ').toLowerCase().includes(q)); list.replaceChildren(...l.length ? l.flatMap(([t, d]) => [h('h3', {}, t), h('p', {}, d)]) : [h('p', { className: 'note' }, 'Nothing about this was found.')]) }
  draw(''); dialog(true, h('h2', {}, 'What everything does'), h('input', { type: 'search', className: 'g-find', placeholder: 'Find a feature', 'aria-label': 'Find a feature', oninput: e => draw(e.target.value.trim().toLowerCase()) }), list, h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Close')))
}
const aboutBox = () => dialog(false, h('h2', {}, 'Tezroid ' + A.version()), h('p', {}, 'Tez Reader for Android: a fast novel reader with word fixes, AI translation, a narrator and a place to write.'), h('p', { className: 'note' }, `Your novels stay on this ${PC}. Text is sent out only when you use an online AI tool. Novels from a link are fetched straight from their site.`), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Close')))

let menuOpen = -1 // a menu of the bar, or 99 for one that belongs to a button
let menuBtn = null
const tidy = l => l.filter(x => x === '' || x).filter((x, k, a) => x !== '' || k > 0 && a[k - 1] !== '' && k < a.length - 1)
const dropDown = (name, l) => h('div', { id: 'drop', role: 'menu', 'aria-label': name }, l.map(x => x === '' ? h('hr') : typeof x === 'string' ? h('small', {}, x) : h('button', { role: x[3] ? 'menuitemradio' : 'menuitem', 'aria-checked': x[3] ? String(!!x[4]) : null, onclick: () => { closeMenu(); x[1]() } }, h('span', {}, x[3], x[0]), x[4] && h('span', { className: 'tick', 'aria-hidden': 'true' }, '✓'))))
function popMenu (b, items) {
  const again = menuBtn === b && menuOpen === 99; closeMenu(); if (again) return
  menuOpen = 99; menuBtn = b; const d = dropDown('Options', tidy(items)); d.className = 'pop'; document.body.append(d)
  b.setAttribute('aria-expanded', true)
}
function closeMenu () { if (menuOpen < 0) return; menuOpen = -1; $('#drop')?.remove(); menuBtn.setAttribute('aria-expanded', false) }
