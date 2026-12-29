'use strict'
/* File, Settings and Help, the same on every screen. */
const GUIDE = [
  ['Find the books on your phone', 'Tap Add, then Scan the phone for books. Tezroid lists the EPUB and PDF files in the storage, and you choose which ones go in your library.'],
  ['Open a novel', 'Tap Add, then Open a file. EPUB, PDF and ZIP files work. You can also share a book to Tezroid from another app. The library keeps its own copy.'],
  ['Read', 'Tap the middle of the page for chapters, narrator, AI, notes and text settings. In pages mode, swipe, or tap the left or right side. Text has the choice between scrolling and pages.'],
  ['Get a novel from a website', "Tap Add, then Novel from a link, and paste the address of the novel's page. In your browser you can also share the page to Tezroid. New chapters are added later without touching your place, notes or changes."],
  ['Fix a wrong name', 'Hold a word in the text and choose Fix word. You can change it in this novel or in all of them.'],
  ['Tidy up a novel', 'On its page, or when you hold its cover, choose Refine to find missing chapters and to change the title, cover and summary. Remove watermarks takes out lines that websites add.'],
  ['Translate', 'Tap AI, choose your tool and language, then this chapter or the whole novel. To see the text from before, use the Original button at the top. To take a translation out again, use Remove translation in the AI sheet.'],
  ['Listen', "Tap Listen. The narrator reads with the voices of your phone, also while the screen is off. You can pause it from the notification or your headphones."],
  ['Notes and bookmarks', 'Hold a word, stretch the selection, and choose Note. The bookmark sign is at the top.'],
  ['Write your own', 'Tap Write at the bottom of the library.'],
  ['Give a novel a cover', 'Hold the novel and choose Cover. Use your own picture, or let AI make one.'],
  ['Change the colors', 'Tap the small round icon in the library, or Settings, then Theme. Pick blue, green or red, and light or dark. It changes the whole app.'],
  ['Take a novel elsewhere', 'In the options of a novel, choose Export. You get a new EPUB with your changes, translations and pictures, to save or to share.'],
  ['Keep your library safe', 'Android deletes the library if you uninstall the app. In Settings, Back up and restore saves everything in one file. It also brings the library over from your PC.']
]
const guideBox = () => dialog(true, h('h2', {}, 'How to use Tezroid'), h('div', { className: 'guide' }, GUIDE.flatMap(([t, d]) => [h('h3', {}, t), h('p', {}, d)])), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Close')))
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
