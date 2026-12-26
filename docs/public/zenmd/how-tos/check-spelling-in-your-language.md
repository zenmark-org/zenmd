# Check spelling in your language

Check pages in Romanian as well as English, or in any language you have dictionary files for. You set it up on the command line, and Zenmark checks your pages in the languages you turned on.

## Before you start

You need a build of Zenmark with the Vale add-on, which is what checks spelling. English is built in. `zenmd check` does not check spelling; the alerts are in Zenmark, under Problems.

A **language** is a full word list. [My Dictionary and a folder's dictionary](act-on-selected-text.md) are something else: single words you add, and they work in every language.

## Steps

1. Install Romanian. This downloads one file of 0.6 MB from the npm registry (`dictionary-ro`, the Rospell word list 3.3.10, used under MPL 1.1), and nothing else is ever downloaded:
   ```sh
   zenmd spelling install ro
   ```
2. Or add your own files:
   ```sh
   zenmd spelling add ./fr_FR.dic
   zenmd spelling add ./medical.txt --name "Medical terms"
   ```
   A Hunspell dictionary is a `.dic` with its `.aff` beside it, as LibreOffice and Firefox use. A `.txt` file is a word list, one word a line, and counts on every page. The id is the file's name (`fr_FR.dic` is `fr`); `--id` gives another.
3. See what is installed and what is on:
   ```sh
   zenmd spelling list
   ```

A language is turned on for all folders when you install or add it. If a folder is already open in Zenmark, press the sidebar's Reload button to use the new language.

## Choose the languages

A word is right when any language that is on knows it, so a folder that mixes Romanian and English needs no setup. The cost is that a Romanian typo that is also an English word is not marked.

```sh
zenmd spelling use en ro            # all folders, in config.yml
zenmd spelling use ro --folder      # this folder, in .zenmd.yml
```

A folder's list replaces the global one. An empty list, `languages: []`, turns spelling off.

```yaml
spelling:
  languages: [en, ro]
```

A page can choose too, with `lang: ro` in its frontmatter. Then only that language and your word lists count. `ro-RO` means `ro`.

If a page or a folder names a language that is not installed, the page is not spell checked.

A folder with its own `.vale.ini` keeps full control: these languages do not apply there.

## Romanian

- Inflected forms are known, and words with ă, â, î, ș and ț are checked.
- Words typed without diacritics are marked when they are not words.
- The older ş and ţ, with a cedilla, count as ș and ț. Problems has one row on such a page that suggests the letters with a comma below.
- With Romanian on, words such as *café* on an English page are marked. Add them to your dictionary.

## Remove a language

```sh
zenmd spelling remove ro
```

This deletes its files and takes it out of `config.yml`. English cannot be removed, only turned off.

## Troubleshooting

- **A dictionary is refused:** the message says why. A `.dic` or `.txt` can be at most 20 MB and an `.aff` at most 4 MB, both regular files (not links), in the encoding the `.aff` names. Nothing is installed when a file is refused, and your files are never changed.
- **"Could not download Romanian":** check your connection and run the command again.
- **"Vale was not found, so the files were not tried":** they are installed, but `zenmd` had no Vale to load them with. Set `ZEN_VALE` to a Vale program and add them again to try them.
