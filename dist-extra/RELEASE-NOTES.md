Install [orOS](https://useoros.online) on any Windows or Linux PC or a Mac, or run it from a USB stick, with or without internet. Free forever, MIT.

## Install on this computer

| | File | |
|---|---|---|
| **Windows 10/11** | `orOS-Setup-<version>.exe` | No administrator rights needed. Adds orOS to the Start menu; remove it from Settings › Apps. |
| **Linux (any)** | `orOS-<version>-x86_64.AppImage` | One file, no install: make it executable and double-click. It adds itself to the app menu. |
| **Debian, Ubuntu, Mint** | `oros_<version>_amd64.deb` | Open it with the software installer, or `sudo apt install ./oros_*.deb`. Best choice on Ubuntu 24.04+. |
| **Mac (new, test)** | `orOS-<version>-mac.dmg` | macOS 11+, Apple Silicon and Intel. Drag orOS to Applications. The first time: System Settings › Privacy & Security › **Open Anyway** (macOS 11–14: right-click › Open), because orOS has no paid Apple signature. Or in the Terminal: `curl -fsSL https://github.com/koulaxizis/oros-portable/releases/latest/download/install-mac.sh \| sh` |

The installed orOS uses its own private browser (ungoogled-chromium), works offline, and keeps itself up to date: new orOS versions download in the background and open the next time you start it (Windows setup and AppImage update themselves too; the .deb tells you when a new version is out). Its data stays on this computer (`%LOCALAPPDATA%\orOS` or `~/.local/share/oros`), apart from useoros.online in your browser and from any stick: use Dropbox sync in orOS to carry it over. Windows may say "Windows protected your PC" because the setup is not signed yet: choose "More info" › "Run anyway".

**orOS Studio with your plugins and sound card:** the installers and the full stick edition carry [orOS Bridge](https://github.com/koulaxizis/oros-bridge), which starts with orOS by itself, so Studio can use your VST3 and CLAP plugins and record through your sound card (ASIO® on Windows; JACK, PipeWire, PulseAudio or ALSA on Linux). The pairing code shows up over orOS the first time Studio connects. ASIO is a registered trademark of Steinberg Media Technologies GmbH.

<img src="https://raw.githubusercontent.com/koulaxizis/oros-bridge/main/asio/logo/asio-compatible-bw.png" alt="ASIO Compatible" height="72">

**One icon for orOS, orOS Drive and orOS Bridge:** the Windows setup now also installs [orOS Drive](https://github.com/koulaxizis/oros-drive) (ticked by default; untick it if you do not want it), and the Linux AppImage and .deb carry it too. orOS's tray icon starts it and shows **orOS Drive** (state, Sync now, Pause, Settings) and **orOS Bridge** (ready, pairing code) menus, so there is one icon and one start with the computer. Already have orOS Drive? Run the new setup over it: nothing needs uninstalling, an older Drive is updated, and its settings, Dropbox sign-in and mirrored folders stay. Removing orOS asks whether Drive goes too; if it stays, it gets its own icon back. The portable zips and the stick do not carry Drive.

**Tor button:** the installers and the full stick edition have a **Tor** button next to Internet at the top of orOS. The first press downloads the official Tor Browser (about 110 MB) from torproject.org, checks its signature and keeps it in your orOS folder; after that it opens at once in its own window and updates itself. Each orOS user has their own. [Private browsing](https://github.com/koulaxizis/oros-portable/blob/main/PRIVATE-BROWSING.md)

**Local AI for the Assistant:** the installers and the full stick edition can run a free AI on this computer for orOS's Assistant, so it works without internet and what you write never leaves the computer. Open the Assistant and press **Install local AI** (or System › Local AI): orOS downloads Ollama and a model that suits this computer's memory (about 3 to 7 GB in all, once) and the Assistant uses it with no setting. "More choices" offers a smaller or larger model, the graphics card and Remove, which frees the space. On a stick it stays on the stick; it stops when orOS closes.

**Passwords on web pages:** in the installers and the full stick edition the **Internet** window now opens in the same browser as orOS and carries the orOS add-on, so it fills your orOS Passwords logins, cards and addresses on sites and offers to save new logins (nothing is saved until you press Save in Passwords). Sites you were signed in to in the Internet window ask you to sign in once more.

**Internet window in orOS's light or dark:** the **Internet** window (its tabs, address bar and the sites in it that have a dark look) now follows orOS's own theme instead of the computer's, so a dark orOS on a light Windows no longer opens a white browser. orOS's browser takes the theme when it starts, so after you switch orOS between light and dark, close and open orOS once. On the orOS USB stick it changes at once.

**orOS for Mac (new, test):** `orOS-<version>-mac.dmg` holds orOS as a menu bar app for macOS 11 and later, Apple Silicon and Intel: the orOS icon at the top right (Add or search, Open orOS, orOS Drive, Start with the computer), orOS in a window of an installed Chromium, Brave, Edge or Chrome (otherwise Safari), Mail through Proton Mail Bridge, notifications in Notification Center and updates by itself. Not on the Mac yet: the bundled browser, the local AI, the Tor button and orOS Bridge. Nobody on the team has a Mac, so tell us what works and what does not.

**orOS notifications on the computer:** while orOS runs, a notification you are not looking at (the window is minimised or behind others) also shows as the computer's own notification: a Windows 10/11 toast that stays in the notification centre, or the desktop's notification on Linux. A click opens orOS at that app. orOS's own switches, focus modes and quiet hours still apply, and private apps (Passwords, Diary, Mail and the like) show no text. New switch in orOS Settings › Notifications › **Reminders with orOS closed** (off until you turn it on): reminders come even when no orOS window is open.

**Local AI answers again, and faster:** the local AI now reads up to 16,000 tokens (8,000 on computers under 7 GB of memory), so the Assistant's request is no longer cut and the model answers instead of staying silent. With a graphics card on, the processor's own graphics help too, and from 24 GB of memory two models stay loaded, so switching between them is quick.

**Tools for orOS's apps (Windows):** the Software Center (System › Software center) has a new **Tools** shelf: qpdf, ImageMagick, ExifTool, Tesseract (OCR with Greek), FFmpeg, Pandoc and Blender, each with **Install** (through winget, checked against its publisher's hash), **Remove** and a **Guide** in orOS Help that says what it does and which orOS apps use it. orOS apps (Files, Photo Lab, Scanner & PDF, Montage, Writer, Mockups) then hand heavy jobs to them through orOS Bridge 0.18.0, which runs only its own named jobs (compress a PDF for print, OCR, convert a video…), never other commands. Ghostscript is no longer on winget: install it from ghostscript.com and orOS Bridge finds it.

**The tray says when Claude cannot reach orOS:** when orOS Gate has lost its link for more than a few minutes while orOS is open, the tray menu shows **⚠ orOS Gate: Claude cannot reach orOS since HH:MM**, and after 10 minutes one notification says so. orOS then reconnects by itself.

**Shut down later, keep awake, free up space:** Quick settings › Restart or shut down › **Later…** shuts down, restarts, sleeps or hibernates the computer after a time you choose; the computer keeps the timer, so it holds with orOS closed. **Keep awake** now also holds while a long job runs (a Studio export, a Photo Lab batch, a big sync) and lets go when it ends. In Files › Space, **Free up space on this computer** shows what temporary files, thumbnails, crash reports, shader and browser caches and the Recycle Bin take, and removes only what you tick.

**winget installs over a running orOS:** a silent install or update (such as `winget install koulaxizis.orOS`) now closes a running orOS first instead of stopping half way.

**orOS Gate stays reachable:** the tray's 10-minute check no longer restarts the background orOS when there is no update to install, so Claude no longer hears "orOS is closed" for a minute.

**What plays, from the tray:** while orOS Music, Radio or Podcasts plays, the orOS tray menu shows **Now playing** with the title and Play/Pause, Previous, Next, Stop and Open, so you can control it without bringing orOS forward. The menu follows the window that started playing last.

**Radio with its extras in the installed orOS:** Radio stations now play through the installed orOS on this computer, so the light show, the wallpaper that moves to the beat, the song titles and Music's equalizer work with stations too. Only https stations pass, only for orOS's own pages, never through a server of ours.

**Claude desktop on Linux installs again:** Anthropic's package source no longer has the file orOS read first, so installing or updating Claude desktop from orOS on Linux failed. orOS now reads the signed files the source still has and checks their signature as before.

**Claude works with orOS behind other windows:** an orOS window that is minimised or behind other windows no longer slows down, so what Claude asks through orOS Gate (a Layout change, a Studio import and the rest) runs at once instead of waiting until you bring orOS to the front. With every orOS window closed, the orOS in the tray answers as before when **Keep the Gate open on this computer while orOS is closed** is on in orOS Settings › Connected services › orOS Gate.

**Check orOS…:** a new item in the orOS icon's menu checks orOS's files, its local server, its browser profile, the background orOS for the Gate, orOS Drive and orOS Bridge, and shows what it found. When something is not running it asks once and only starts it; it never stops anything or touches your data.

**orOS always opens on your own profile:** if orOS was still starting in the background when you opened it, the window could open on another browser's empty profile and look as if Dropbox had never been set up. orOS now waits for its own profile and opens there, or says that orOS is still running in the background.

**AI usage on this computer:** orOS's «AI usage» widget can now show your Claude plan's 5-hour and weekly limits while Claude Code runs on this computer: press **Set up Claude Code** in orOS Settings › Connected services › AI usage (orOS adds its status line only when Claude Code has none, and keeps only those limits). The Claude API ring reads its cost here with an Anthropic Admin key, which stays on this computer and is used only for the cost report.

**Computer games and the battery:** orOS's Game Center lists and starts the games that Steam, Heroic (Epic, GOG, Amazon) and Lutris installed on this computer, and the Computer card in orOS Settings › Device shows the battery's health and charge cycles.

**Offline maps and two languages:** orOS Maps can now download its offline map packs in the installed orOS and on the stick too (the computer fetches them for the page, only from the Protomaps map builds). The tray, notifications and sign-in page speak English and Greek; other languages come from volunteers.

**orOS Drive 0.13.0 inside:** folders travel too, empty ones included (only an empty folder is ever removed, so no file is lost); a change made in orOS reaches the computer within about half a minute; encyclopedias (Kiwix ZIM), offline maps and AI models are no longer synced unless you choose **Sync library files too** for a folder; on Linux the `~/orOS` folder is on by default. From 0.12.0: orOS sees which files this computer is still uploading and can ask for one first (Files › Drive shows the queue). Hiding this computer's own folder in Windows Explorer no longer copies it into Drive's Trash; the Trash keeps at most 20 GB or a tenth of the disk, and Drive's settings page shows its size with an **Empty the trash** button. From 0.11.0: **Back up to a disk** (new, in Drive's settings) keeps dated copies of the folders you choose on a plugged-in disk, daily or each time the disk comes back, the last 7 by default; unchanged files take no extra room where the disk allows, a copy that did not finish is removed, and **Restore** puts a folder or a file next to the original, never over it. A Dropbox account is now told apart by its account, not its email, so two accounts with one email never mix. **Open orOS** goes straight to the orOS desktop. From 0.10.0: Drive can be set up with the sign-in orOS already has, without signing in to Dropbox again; signing out of Drive then leaves orOS signed in. **Usual folders in one click** adds Documents, Pictures, Music, Videos, Downloads and Desktop (only those that exist and are not mirrored yet). On Linux, a file saved in the `~/orOS` folder without internet waits on this computer and goes up when the connection is back (before, the save could be lost); the computer's own folders are no longer shown there; folders can be kept for use without internet; and big files take half the memory while they upload. A file that changes every minute waits its turn instead of pushing the others back. As before, in Windows Explorer's orOS folder this computer's own folders are not shown, and a folder bigger than the cloud's free space waits for **Add anyway**.

**Start page:** the **Internet** window now opens on the orOS Start page (search, your favourite bookmarks and a Tor button) instead of a blank search page.

**No "Save password?" from the browser:** orOS's browser no longer offers to save passwords, addresses or cards (it popped up over the sync passphrase); orOS Passwords keeps them.

**Tray icon on Windows:** the installed orOS puts its icon in the tray every time you open it (click it to add a task or search, or press Ctrl+Alt+Shift+Space). Before, it appeared only with "Start with the computer" on, so it was gone after a restart or an update.

**Smart bar on the desktop (Windows):** tick **Smart bar on the desktop** in the orOS tray menu and orOS's top bar (your smart chips, the clock and the date) docks as a thin strip at the top of the screen, above every window; maximised windows stay below it. A chip opens its app in the main orOS window. Fixed in this version: the strip used to show the browser's own title bar instead, so it looked like a small orOS window.

**Local folders for Claude:** in orOS Settings › Connected services › orOS Gate › Local folders for Claude (temporary), type the path of a folder on this computer (for example `C:\Users\you\Desktop\Book pictures`) so orOS Layout can use it through orOS Gate: a read folder is only read (what Layout uses is copied into the document), a write folder only takes new files such as the print PDF and never has a file replaced. orOS checks every call against the folder you opened: nothing outside it, and no shortcut, symbolic link or junction that leads elsewhere. Each folder ends after 30 days, and Pause stops them all at once.

**Users:** add people in orOS Settings › Users; each has their own orOS, password and Internet window, and there is an optional guest. Encrypting each user's files is optional and only on orOS Live USB.

Also from free package managers: `scoop bucket add oros https://github.com/koulaxizis/oros-portable` and `scoop install oros`, or `winget install koulaxizis.orOS` (once the package is listed there). [Code signing policy](https://github.com/koulaxizis/oros-portable#code-signing-policy)

## Run from a USB stick

### Which file do I download?

| | **orOS-Portable** (full) | **orOS-Portable-lite** |
|---|---|---|
| Size | about 455 MB download, 1–1.5 GB on the stick | about 36 MB |
| Browser | its own private browser (ungoogled-chromium), for Windows and Linux | none: uses one installed on the PC (Chromium, Brave, Edge or Chrome) |
| Works on | any Windows 10/11 or 64-bit Linux PC, the same everywhere | Windows (Edge is always there); Linux only if a Chromium-family browser is installed |
| Google / Microsoft | none | often runs inside Edge or Chrome |
| Watch out | — | a PC with an older browser than the last one used may not open your profile |

**Not sure? Take the full edition.** Pick lite only for a small download or a small stick. Both run from the stick and keep your data on it.

**Stick size:** 32 GB or more recommended (64 GB is ideal and usually faster); 8 GB is the minimum. Format the stick as **NTFS** (on Linux, exFAT and FAT32 cannot hold the browser's data), unzip, and copy everything inside the `orOS-Portable` folder to the stick. Then double-click `orOS.exe` (Windows) or run `./orOS` (Linux).

`orOS-sticktest-*`: optional speed test. Copy it onto a stick and run it there to see whether the stick is fast enough. Files ending in `-src` and `SOURCES.txt`: the source code of everything in this release.

**Check your download:** every file has a `.sha256` beside it with its checksum. Linux: `sha256sum -c orOS-Portable-<version>.zip.sha256` in the download folder. Windows: in PowerShell, `Get-FileHash orOS-Portable-<version>.zip` must show the same code as the `.sha256` file (open it with Notepad).

---

Εγκαθιστάς το [orOS](https://useoros.online) σε οποιονδήποτε υπολογιστή με Windows ή Linux ή σε Mac, ή το τρέχεις από USB stick, με ή χωρίς internet. Δωρεάν για πάντα, MIT.

## Εγκατάσταση στον υπολογιστή

| | Αρχείο | |
|---|---|---|
| **Windows 10/11** | `orOS-Setup-<έκδοση>.exe` | Δεν χρειάζεται διαχειριστής. Μπαίνει στο μενού Έναρξη· αφαιρείται από Ρυθμίσεις › Εφαρμογές. |
| **Linux (κάθε διανομή)** | `orOS-<έκδοση>-x86_64.AppImage` | Ένα αρχείο χωρίς εγκατάσταση: το κάνεις εκτελέσιμο και διπλό κλικ. Μπαίνει μόνο του στο μενού εφαρμογών. |
| **Debian, Ubuntu, Mint** | `oros_<έκδοση>_amd64.deb` | Το ανοίγεις με το κέντρο λογισμικού ή `sudo apt install ./oros_*.deb`. Η καλύτερη επιλογή σε Ubuntu 24.04+. |
| **Mac (νέο, δοκιμαστικό)** | `orOS-<έκδοση>-mac.dmg` | macOS 11+, Apple Silicon και Intel. Σύρε το orOS στις Εφαρμογές. Την πρώτη φορά: Ρυθμίσεις συστήματος › Απόρρητο και ασφάλεια › **Άνοιγμα ούτως ή άλλως** (macOS 11–14: δεξί κλικ › Άνοιγμα), επειδή το orOS δεν έχει πληρωμένη υπογραφή Apple. Ή στο Τερματικό: `curl -fsSL https://github.com/koulaxizis/oros-portable/releases/latest/download/install-mac.sh \| sh` |

Το εγκατεστημένο orOS έχει δικό του ιδιωτικό browser (ungoogled-chromium), δουλεύει χωρίς internet και ενημερώνεται μόνο του: οι νέες εκδόσεις του orOS κατεβαίνουν στο παρασκήνιο και ανοίγουν την επόμενη φορά που θα το ξεκινήσεις (ο εγκαταστάτης των Windows και το AppImage αναβαθμίζονται κι αυτά· το .deb σε ειδοποιεί όταν βγει νέα έκδοση). Τα δεδομένα του μένουν σε αυτόν τον υπολογιστή (`%LOCALAPPDATA%\orOS` ή `~/.local/share/oros`), χωριστά από το useoros.online στον browser σου και από κάθε stick: για να τα μεταφέρεις, χρησιμοποίησε το Dropbox sync του orOS. Τα Windows μπορεί να πουν «Τα Windows προστάτευσαν τον υπολογιστή σας», επειδή ο εγκαταστάτης δεν είναι ακόμα υπογεγραμμένος: «Περισσότερες πληροφορίες» › «Εκτέλεση οπωσδήποτε».

**Κουμπί Tor:** οι εγκαταστάτες και η πλήρης έκδοση για stick έχουν κουμπί **Tor** δίπλα στο Internet, στην πάνω μπάρα του orOS. Το πρώτο πάτημα κατεβάζει το επίσημο Tor Browser (περίπου 110 MB) από το torproject.org, ελέγχει την υπογραφή του και το κρατά στον φάκελο του orOS· μετά ανοίγει αμέσως σε δικό του παράθυρο και ενημερώνεται μόνο του. Κάθε χρήστης του orOS έχει το δικό του. [Ιδιωτική περιήγηση](https://github.com/koulaxizis/oros-portable/blob/main/PRIVATE-BROWSING.md#ιδιωτική-περιήγηση-με-το-oros-portable)

**Τοπικό AI για τον Βοηθό:** οι εγκαταστάτες και η πλήρης έκδοση για stick μπορούν να τρέχουν ένα δωρεάν AI σε αυτόν τον υπολογιστή για τον Βοηθό του orOS, ώστε να δουλεύει χωρίς internet και ό,τι γράφεις να μη φεύγει ποτέ από τον υπολογιστή. Άνοιξε τον Βοηθό και πάτα **Εγκατάσταση τοπικού AI** (ή Σύστημα › Τοπικό AI): το orOS κατεβάζει το Ollama και ένα μοντέλο που ταιριάζει στη μνήμη του υπολογιστή (περίπου 3 έως 7 GB συνολικά, μία φορά) και ο Βοηθός το χρησιμοποιεί χωρίς καμία ρύθμιση. Οι "Περισσότερες επιλογές" δίνουν μικρότερο ή μεγαλύτερο μοντέλο, την κάρτα γραφικών και Αφαίρεση, που ελευθερώνει τον χώρο. Σε stick μένει στο stick· σταματά όταν κλείνει το orOS.

**Κωδικοί στις σελίδες:** στους εγκαταστάτες και στην πλήρη έκδοση για stick το παράθυρο **Internet** ανοίγει πια στον ίδιο browser με το orOS και έχει το add-on του orOS, οπότε συμπληρώνει τους κωδικούς, τις κάρτες και τις διευθύνσεις από τους Κωδικούς του orOS και προτείνει να αποθηκεύσεις νέους κωδικούς (τίποτα δεν αποθηκεύεται αν δεν πατήσεις Αποθήκευση στους Κωδικούς). Οι σελίδες όπου ήσουν συνδεδεμένος στο παράθυρο Internet θα ζητήσουν μία φορά ξανά σύνδεση.

**Το παράθυρο Internet στο φωτεινό ή σκούρο του orOS:** το παράθυρο **Internet** (οι καρτέλες, η γραμμή διευθύνσεων και οι σελίδες που έχουν σκούρα εμφάνιση) ακολουθεί πια το θέμα του orOS και όχι του υπολογιστή, οπότε ένα σκούρο orOS σε φωτεινά Windows δεν ανοίγει πια λευκό browser. Ο browser του orOS παίρνει το θέμα όταν ξεκινά, οπότε αφού αλλάξεις το orOS σε φωτεινό ή σκούρο, κλείσε και άνοιξε το orOS μία φορά. Στο orOS USB αλλάζει αμέσως.

**orOS για Mac (νέο, δοκιμαστικό):** το `orOS-<έκδοση>-mac.dmg` έχει το orOS ως εφαρμογή της γραμμής μενού για macOS 11 και νεότερα, Apple Silicon και Intel: το εικονίδιο του orOS πάνω δεξιά (Προσθήκη ή αναζήτηση, Άνοιγμα orOS, orOS Drive, Εκκίνηση με τον υπολογιστή), το orOS σε παράθυρο ενός εγκατεστημένου Chromium, Brave, Edge ή Chrome (αλλιώς Safari), το Mail μέσω Proton Mail Bridge, ειδοποιήσεις στο Κέντρο ειδοποιήσεων και ενημερώσεις μόνο του. Δεν υπάρχουν ακόμα στο Mac: ο ενσωματωμένος browser, το τοπικό AI, το κουμπί Tor και το orOS Bridge. Κανείς στην ομάδα δεν έχει Mac, οπότε πες μας τι δουλεύει και τι όχι.

**Οι ειδοποιήσεις του orOS στον υπολογιστή:** όσο τρέχει το orOS, μια ειδοποίηση που δεν βλέπεις (το παράθυρο είναι ελαχιστοποιημένο ή πίσω από άλλα) εμφανίζεται και ως ειδοποίηση του υπολογιστή: toast των Windows 10/11 που μένει στο κέντρο ειδοποιήσεων, ή ειδοποίηση της επιφάνειας εργασίας στο Linux. Με ένα κλικ ανοίγει το orOS σε εκείνη την εφαρμογή. Ισχύουν οι διακόπτες, οι λειτουργίες εστίασης και οι ώρες ησυχίας του orOS, και οι ιδιωτικές εφαρμογές (Κωδικοί, Ημερολόγιο σκέψεων, Mail κ.ά.) δεν δείχνουν κείμενο. Νέος διακόπτης στις Ρυθμίσεις › Ειδοποιήσεις του orOS › **Υπενθυμίσεις με το orOS κλειστό** (κλειστός μέχρι να τον ανοίξεις): οι υπενθυμίσεις έρχονται ακόμα κι όταν δεν είναι ανοιχτό κανένα παράθυρο του orOS.

**Το τοπικό AI απαντά ξανά, και πιο γρήγορα:** το τοπικό AI διαβάζει πια έως 16.000 tokens (8.000 σε υπολογιστές με λιγότερα από 7 GB μνήμης), οπότε το αίτημα του Βοηθού δεν κόβεται και το μοντέλο απαντά αντί να μένει σιωπηλό. Με την κάρτα γραφικών ανοιχτή βοηθούν και τα γραφικά του επεξεργαστή, και από 24 GB μνήμης μένουν φορτωμένα δύο μοντέλα, οπότε η εναλλαγή είναι γρήγορη.

**Εργαλεία για τις εφαρμογές του orOS (Windows):** το Κέντρο λογισμικού (Σύστημα › Κέντρο λογισμικού) έχει νέο ράφι **Εργαλεία**: qpdf, ImageMagick, ExifTool, Tesseract (OCR με ελληνικά), FFmpeg, Pandoc και Blender, το καθένα με **Εγκατάσταση** (μέσω winget, με έλεγχο του hash του εκδότη), **Αφαίρεση** και **Οδηγό** στη Βοήθεια του orOS που λέει τι κάνει και ποιες εφαρμογές του orOS το χρησιμοποιούν. Οι εφαρμογές του orOS (Αρχεία, Εργαστήριο εικόνας, Σαρωτής & PDF, Μοντάζ, Κειμενογράφος, Μακέτες) τους δίνουν τότε βαριές δουλειές μέσω του orOS Bridge 0.18.0, που τρέχει μόνο τις δικές του συγκεκριμένες δουλειές (συμπίεση PDF για τυπογραφείο, OCR, μετατροπή βίντεο…), ποτέ άλλες εντολές. Το Ghostscript δεν υπάρχει πια στο winget: εγκατάστησέ το από το ghostscript.com και το orOS Bridge το βρίσκει.

**Το εικονίδιο λέει όταν το Claude δεν φτάνει το orOS:** όταν το orOS Gate έχει χάσει τη σύνδεσή του για περισσότερο από λίγα λεπτά ενώ το orOS είναι ανοιχτό, το μενού του εικονιδίου δείχνει **⚠ orOS Gate: το Claude δεν φτάνει το orOS από τις ΩΩ:ΛΛ**, και μετά από 10 λεπτά μία ειδοποίηση το λέει. Το orOS ξανασυνδέεται μετά μόνο του.

**Τερματισμός αργότερα, ξύπνιο, ελεύθερος χώρος:** στις Γρήγορες ρυθμίσεις, το Επανεκκίνηση ή τερματισμός › **Αργότερα…** κλείνει, επανεκκινεί, βάζει σε αναστολή ή αδρανοποίηση τον υπολογιστή μετά από όσο χρόνο διαλέξεις· τον χρόνο τον κρατά ο υπολογιστής, οπότε ισχύει και με το orOS κλειστό. Το **Μείνε ξύπνια** κρατά πια ξύπνιο τον υπολογιστή και όσο τρέχει μια μεγάλη εργασία (εξαγωγή στο Studio, μαζική επεξεργασία στο Photo Lab, μεγάλος συγχρονισμός) και τον αφήνει όταν τελειώσει. Στα Αρχεία › Χώρος, η κάρτα **Ελευθέρωσε χώρο σε αυτόν τον υπολογιστή** δείχνει πόσο πιάνουν τα προσωρινά αρχεία, οι μικρογραφίες, οι αναφορές σφαλμάτων, οι μνήμες shader και φυλλομετρητών και ο Κάδος, και σβήνει μόνο όσα τσεκάρεις.

**Το winget εγκαθιστά πάνω σε ανοιχτό orOS:** μια σιωπηλή εγκατάσταση ή ενημέρωση (όπως `winget install koulaxizis.orOS`) κλείνει πια πρώτα το ανοιχτό orOS αντί να σταματά στη μέση.

**Το orOS Gate μένει διαθέσιμο:** ο έλεγχος του εικονιδίου κάθε 10 λεπτά δεν ξεκινά πια ξανά το orOS του παρασκηνίου όταν δεν υπάρχει ενημέρωση για εγκατάσταση, οπότε ο Claude δεν ακούει πια «το orOS είναι κλειστό» για ένα λεπτό.

**Ό,τι παίζει, από το εικονίδιο:** όσο παίζει η Μουσική, το Ραδιόφωνο ή τα Podcasts του orOS, το μενού του εικονιδίου orOS δείχνει **Παίζει τώρα** με τον τίτλο και Αναπαραγωγή/Παύση, Προηγούμενο, Επόμενο, Διακοπή και Άνοιγμα, ώστε να το χειρίζεσαι χωρίς να φέρεις μπροστά το orOS. Το μενού ακολουθεί το παράθυρο που ξεκίνησε τελευταίο να παίζει.

**Ραδιόφωνο με όλα του στο εγκατεστημένο orOS:** οι σταθμοί του Ραδιοφώνου παίζουν πια μέσα από το εγκατεστημένο orOS αυτού του υπολογιστή, οπότε το light show, η ταπετσαρία που κινείται στον ρυθμό, οι τίτλοι των τραγουδιών και ο ισοσταθμιστής της Μουσικής δουλεύουν και με σταθμούς. Περνούν μόνο σταθμοί https, μόνο για τις σελίδες του ίδιου του orOS, ποτέ μέσα από δικό μας server.

**Το Claude desktop εγκαθίσταται ξανά σε Linux:** η πηγή πακέτων της Anthropic δεν έχει πια το αρχείο που διάβαζε πρώτο το orOS, οπότε η εγκατάσταση ή η ενημέρωση του Claude desktop από το orOS σε Linux αποτύγχανε. Το orOS διαβάζει πια τα υπογεγραμμένα αρχεία που έχει ακόμη η πηγή και ελέγχει την υπογραφή τους όπως πριν.

**Το Claude δουλεύει με το orOS πίσω από άλλα παράθυρα:** ένα παράθυρο του orOS που είναι ελαχιστοποιημένο ή πίσω από άλλα δεν επιβραδύνεται πια, οπότε ό,τι ζητά το Claude μέσω του orOS Gate (μια αλλαγή στη Σελιδοποίηση, μια εισαγωγή στο Studio και τα υπόλοιπα) γίνεται αμέσως, χωρίς να περιμένει να φέρεις το orOS μπροστά. Με όλα τα παράθυρα του orOS κλειστά, απαντά όπως πριν το orOS του εικονιδίου, όταν είναι ανοιχτό το **Η πύλη μένει ανοιχτή σε αυτόν τον υπολογιστή όσο το orOS είναι κλειστό** στις Ρυθμίσεις του orOS › Συνδεδεμένες υπηρεσίες › orOS Gate.

**Έλεγχος του orOS…:** ένα νέο στοιχείο στο μενού του εικονιδίου orOS ελέγχει τα αρχεία του orOS, τον τοπικό του διακομιστή, το προφίλ του browser, το orOS στο παρασκήνιο για το Gate, το orOS Drive και το orOS Bridge, και δείχνει τι βρήκε. Όταν κάτι δεν τρέχει, ρωτά μία φορά και απλώς το ξεκινά· δεν σταματά ποτέ τίποτα και δεν αγγίζει τα δεδομένα σου.

**Το orOS ανοίγει πάντα στο δικό σου προφίλ:** αν το orOS ξεκινούσε ακόμη στο παρασκήνιο όταν το άνοιγες, το παράθυρο μπορούσε να ανοίξει στο άδειο προφίλ άλλου browser και να μοιάζει σαν να μην είχε στηθεί ποτέ το Dropbox. Το orOS περιμένει πια το δικό του προφίλ και ανοίγει εκεί, ή λέει ότι το orOS τρέχει ακόμη στο παρασκήνιο.

**Χρήση AI σε αυτόν τον υπολογιστή:** το widget «Χρήση AI» του orOS δείχνει πια τα όρια 5 ωρών και εβδομάδας του πλάνου Claude όσο τρέχει το Claude Code σε αυτόν τον υπολογιστή: πάτησε **Ρύθμιση του Claude Code** στις Ρυθμίσεις του orOS › Συνδεδεμένες υπηρεσίες › Χρήση AI (το orOS βάζει τη γραμμή κατάστασής του μόνο όταν το Claude Code δεν έχει καμία, και κρατά μόνο αυτά τα όρια). Ο δακτύλιος του Claude API διαβάζει εδώ το κόστος του με ένα κλειδί Admin της Anthropic, που μένει σε αυτόν τον υπολογιστή και χρησιμοποιείται μόνο για την αναφορά κόστους.

**Παιχνίδια του υπολογιστή και μπαταρία:** το Game Center του orOS δείχνει και ξεκινά τα παιχνίδια που εγκατέστησαν σε αυτόν τον υπολογιστή το Steam, το Heroic (Epic, GOG, Amazon) και το Lutris, και η κάρτα Υπολογιστής στις Ρυθμίσεις του orOS › Συσκευή δείχνει την υγεία και τους κύκλους φόρτισης της μπαταρίας.

**Χάρτες χωρίς internet και δύο γλώσσες:** οι Χάρτες του orOS κατεβάζουν πια τα πακέτα χαρτών για χρήση χωρίς internet και στο εγκατεστημένο orOS και στο stick (ο υπολογιστής τα φέρνει για τη σελίδα, μόνο από τις εκδόσεις χαρτών του Protomaps). Το εικονίδιο, οι ειδοποιήσεις και η σελίδα σύνδεσης μιλούν Αγγλικά και Ελληνικά· άλλες γλώσσες έρχονται από εθελοντές.

**Μέσα το orOS Drive 0.13.0:** συγχρονίζονται και οι φάκελοι, και οι άδειοι (αφαιρείται μόνο ένας άδειος φάκελος, οπότε δεν χάνεται κανένα αρχείο)· μια αλλαγή στο orOS φτάνει στον υπολογιστή σε περίπου μισό λεπτό· οι εγκυκλοπαίδειες (Kiwix ZIM), οι χάρτες εκτός σύνδεσης και τα μοντέλα AI δεν συγχρονίζονται πια, εκτός αν διαλέξεις **Συγχρονισμός και των βιβλιοθηκών** για έναν φάκελο· σε Linux ο φάκελος `~/orOS` ανοίγει εξ ορισμού. Από το 0.12.0: το orOS βλέπει ποια αρχεία ανεβάζει ακόμη αυτός ο υπολογιστής και μπορεί να ζητήσει ένα πρώτο (τα Αρχεία › Drive δείχνουν την ουρά). Η απόκρυψη του φακέλου αυτού του υπολογιστή στην Εξερεύνηση των Windows δεν τον αντιγράφει πια στον Κάδο του Drive· ο Κάδος κρατά το πολύ 20 GB ή το ένα δέκατο του δίσκου, και η σελίδα ρυθμίσεων του Drive δείχνει το μέγεθός του με κουμπί **Άδειασμα κάδου**. Από το 0.11.0: το **Αντίγραφο σε δίσκο** (νέο, στις ρυθμίσεις του Drive) κρατά αντίγραφα με ημερομηνία από τους φακέλους που διαλέγεις σε έναν δίσκο που συνδέεις, κάθε μέρα ή κάθε φορά που ξαναμπαίνει ο δίσκος, τα τελευταία 7 από προεπιλογή· τα αρχεία που δεν άλλαξαν δεν πιάνουν επιπλέον χώρο όπου το επιτρέπει ο δίσκος, ένα αντίγραφο που δεν ολοκληρώθηκε σβήνεται, και η **Επαναφορά** βάζει έναν φάκελο ή ένα αρχείο δίπλα στο αρχικό, ποτέ από πάνω του. Ένας λογαριασμός Dropbox ξεχωρίζει πια από τον ίδιο τον λογαριασμό και όχι από το email, ώστε δύο λογαριασμοί με ένα email να μη μπερδεύονται ποτέ. Το **Άνοιγμα orOS** πηγαίνει κατευθείαν στην επιφάνεια εργασίας του orOS. Από το 0.10.0: το Drive στήνεται με τη σύνδεση που έχει ήδη το orOS, χωρίς νέα σύνδεση στο Dropbox· η αποσύνδεση από το Drive αφήνει τότε το orOS συνδεδεμένο. Οι **Συνηθισμένοι φάκελοι με ένα κλικ** προσθέτουν τα Έγγραφα, τις Εικόνες, τη Μουσική, τα Βίντεο, τις Λήψεις και την Επιφάνεια εργασίας (μόνο όσα υπάρχουν και δεν αντικατοπτρίζονται ήδη). Σε Linux, ένα αρχείο που αποθηκεύεται στον φάκελο `~/orOS` χωρίς internet περιμένει σε αυτόν τον υπολογιστή και ανεβαίνει όταν επιστρέψει η σύνδεση (πριν μπορούσε να χαθεί η αποθήκευση)· οι φάκελοι αυτού του ίδιου του υπολογιστή δεν φαίνονται πια εκεί· φάκελοι μπορούν να κρατηθούν για χρήση χωρίς internet· και τα μεγάλα αρχεία πιάνουν τη μισή μνήμη όσο ανεβαίνουν. Ένα αρχείο που αλλάζει κάθε λεπτό περιμένει τη σειρά του αντί να καθυστερεί τα άλλα. Όπως πριν, στον φάκελο orOS της Εξερεύνησης των Windows οι φάκελοι αυτού του υπολογιστή δεν φαίνονται, και ένας φάκελος μεγαλύτερος από τον ελεύθερο χώρο του cloud περιμένει το **Προσθήκη έτσι κι αλλιώς**.

**Έξυπνη γραμμή στην επιφάνεια εργασίας (Windows):** τσέκαρε **Έξυπνη γραμμή στην επιφάνεια εργασίας** στο μενού του εικονιδίου orOS και η πάνω γραμμή του orOS (οι έξυπνες κάρτες σου, η ώρα και η ημερομηνία) κολλάει σαν λεπτή λωρίδα στην κορυφή της οθόνης, πάνω από όλα τα παράθυρα· τα μεγιστοποιημένα παράθυρα μένουν από κάτω της. Μια κάρτα ανοίγει την εφαρμογή της στο κύριο παράθυρο του orOS. Διορθώθηκε σε αυτή την έκδοση: η λωρίδα έδειχνε τη γραμμή τίτλου του browser και έμοιαζε με μικρό παράθυρο orOS.

**Χρήστες:** προσθέτεις άτομα στις Ρυθμίσεις › Χρήστες του orOS· ο καθένας έχει το δικό του orOS, κωδικό και παράθυρο Internet, και υπάρχει προαιρετικά επισκέπτης. Η κρυπτογράφηση των αρχείων κάθε χρήστη είναι προαιρετική και μόνο στο orOS Live USB.

Και από ελεύθερους διαχειριστές πακέτων: `scoop bucket add oros https://github.com/koulaxizis/oros-portable` και `scoop install oros`, ή `winget install koulaxizis.orOS` (μόλις καταχωριστεί εκεί). [Code signing policy](https://github.com/koulaxizis/oros-portable#code-signing-policy)

## Από USB stick

### Ποιο αρχείο να κατεβάσω;

| | **orOS-Portable** (πλήρες) | **orOS-Portable-lite** |
|---|---|---|
| Μέγεθος | περίπου 455 MB λήψη, 1–1,5 GB στο stick | περίπου 36 MB |
| Browser | δικός του ιδιωτικός browser (ungoogled-chromium), για Windows και Linux | κανένας: χρησιμοποιεί όποιον είναι εγκατεστημένος (Chromium, Brave, Edge ή Chrome) |
| Δουλεύει σε | κάθε υπολογιστή με Windows 10/11 ή Linux 64-bit, ίδιο παντού | Windows (ο Edge υπάρχει πάντα)· σε Linux μόνο αν υπάρχει browser τύπου Chromium |
| Google / Microsoft | καθόλου | συχνά τρέχει μέσα σε Edge ή Chrome |
| Προσοχή | — | σε υπολογιστή με παλιότερο browser από τον τελευταίο που χρησιμοποίησες, το προφίλ μπορεί να μην ανοίξει |

**Δεν είσαι σίγουρος; Πάρε το πλήρες.** Το lite μόνο για μικρή λήψη ή μικρό stick. Και τα δύο τρέχουν από το stick και κρατούν τα δεδομένα σου πάνω του.

**Μέγεθος stick:** προτείνονται 32 GB ή περισσότερα (τα 64 GB είναι ιδανικά και συνήθως ταχύτερα)· ελάχιστο 8 GB. Κάνε format το stick σε **NTFS** (σε Linux, το exFAT και το FAT32 δεν μπορούν να κρατήσουν τα δεδομένα του browser), αποσυμπίεσε και αντέγραψε ό,τι είναι μέσα στον φάκελο `orOS-Portable` στο stick. Μετά διπλό κλικ στο `orOS.exe` (Windows) ή `./orOS` (Linux).

`orOS-sticktest-*`: προαιρετικό τεστ ταχύτητας. Το αντιγράφεις στο stick και το τρέχεις από εκεί για να δεις αν το stick είναι αρκετά γρήγορο. Αρχεία που τελειώνουν σε `-src` και `SOURCES.txt`: ο πηγαίος κώδικας όλων όσων περιέχει το release.

**Έλεγξε τη λήψη σου:** κάθε αρχείο έχει δίπλα του ένα `.sha256` με το checksum του. Linux: `sha256sum -c orOS-Portable-<έκδοση>.zip.sha256` στον φάκελο λήψεων. Windows: στο PowerShell, το `Get-FileHash orOS-Portable-<έκδοση>.zip` πρέπει να δείχνει τον ίδιο κωδικό με το αρχείο `.sha256` (άνοιξέ το με το Σημειωματάριο).
