# Import a recipe from a photo or a file

A printed page, a handwritten card, a screenshot or a note can become a page of your folder, in the shape of a page template, such as a recipe in the right category of a [cookbook](keep-a-cookbook.md). Your own agent reads it, and you check the page before anything is saved.

## Before you start

- Open a folder that has page templates. A [cookbook](keep-a-cookbook.md) has the Recipe template and its categories.
- Set up an agent: see [Ask an agent about selected text](ask-an-agent.md#set-up-an-agent).
- A photo needs an agent that takes pictures: `preset: claude`, or a model server (`endpoint:`) with a model that can see. An agent started with `run` gets text only.

## In Zenmark

1. Choose **File › New from Photo or File…** and pick 1 to 6 photos (a recipe over two pages), or one text file (`.md` or `.txt`, at most 48,000 characters), with up to 6 [photos of its own](#a-text-file-with-its-photos) if you like. Photos are JPEG or PNG; a Mac also reads HEIC and WebP.
2. Check the **Template**. A folder's rules choose it for you. With more than one agent set up, choose the **Agent** too.
3. Mark each photo **Recipe text** or **Dish photo**. At most one is the dish photo: it becomes the recipe's picture and is never sent to the agent.
4. Press **Read**. The first time, a dialog shows the photos and the exact text that will be sent; **Allow** sends them.
5. Check the page beside your photo. **To check** lists what the agent was unsure of, required fields the original does not give, and the problems `zenmd check` finds. **Source** lets you correct the text.
6. Choose the **Category** if the agent picked none, and press **Save**. The page opens, and the recipe shows in its category.

## The pictures

A screenshot often holds pictures too: the dish at the top, a photo beside a step. Your agent says where they are in the photo, and Zenmark cuts them out itself. It trims a plain border (at most a tenth of each side), makes a large one smaller and saves it as JPEG without the camera's details. Nothing is redrawn or filtered.

- Each picture shows under the original with its role: **Cover**, a step, or **Not used**. Change the role, or untick the picture to leave it out. The page beside it shows where it goes.
- The cover is saved as `assets/images/<category folder>/<page>.jpeg`, such as `assets/images/recipes/soups/lentil-tomato-soup.jpeg`. The recipe and its card show it by that name, so the page has no `cover:` line.
- A step photo is saved beside it as `<page>-<step>.jpeg` and linked under its step. When you save, the links are added to the page; they are not in **Source** before.
- With a **Dish photo**, that photo is the cover, as above.
- A text file brings the pictures it links from its own folder or a folder below it: one before the first section is the cover, one in a step goes under that step. Pictures on the web are not fetched.

At most 12 pictures are taken from one import, and no file is ever replaced.

## A text file with its photos

A recipe you already have as a text file can bring its photos in the same go. Choose the text file together with 1 to 6 photos. The agent reads the text only, and is asked exactly what it is asked for the text file alone; the photos are never sent to it, so an agent that gets text only will do.

- The photos show as thumbnails under the text. After **Read**, each has a role: **Cover**, **Step 1**, **Step 2** and so on, or **Leave out**.
- The first photo is the cover and the next ones are steps 1, 2, 3 and so on, in the order chosen. A photo past the last step is left out, and **To check** says so.
- Two photos may have the same step; both are kept. There is one cover.
- If you edit the text and remove a step, a photo that had it becomes **Leave out**, with a note.
- A photo is used whole. It is turned upright, trimmed, made smaller if large and saved without the camera's details, under the same names as the pictures above.
- If the text file also links a picture for the same role, the photo you chose wins, and **To check** says so.

**Keep the original** also saves the photo in `assets/originals/` and links the page's `source` to it. It is off until you turn it on, and is remembered for the folder. A kept photo is published if you export the folder as a website.

## From the command line

```sh
zenmd import card.jpg                                   # print the page; nothing is written
zenmd import card.jpg --save                            # write it and print its path
zenmd import page1.jpg page2.jpg --dish soup.jpg --save
zenmd import voice-note.txt --template recipe --folder recipes/soups --save
zenmd import screenshot.png --dry-run                   # list what --save would write, with sizes
zenmd import screenshot.png --save --no-images          # the text only
zenmd import soup.md soup.jpg soak.jpg cook.jpg --save  # cover, step 1 and step 2
zenmd import soup.md 1.jpg 2.jpg --dish 2.jpg --save    # 2.jpg is the cover, 1.jpg step 1
zenmd import soup.md soup.jpg --step 3=cook.jpg --save  # cook.jpg is the photo of step 3
```

With a text file, `--dry-run` shows each photo's role, and `--no-images` leaves the photos out.

With `--save` and no category that fits, `zenmd import` writes nothing and lists the folders you can give to `--folder`. See the [command-line reference](../reference/cli.md).

## What is sent, and what stays

- The agent gets the photos or the text (never the photos chosen with a text file), the template's fields, headings and skeleton, the syntax of the template's blocks and the category titles. File names, paths and other pages are not sent. A text file is sent as it is, with the links it holds.
- Each photo is turned upright, made at most 2,000 pixels long and saved again first, so the camera's details, such as where it was taken, are not sent or kept. The file you chose is not changed.
- A model server must be on this Mac. Before it gets its first photo, Zenmark checks that the model can see it.
- The page is built by Zenmark, not by the agent: only the template's fields are kept, raw HTML is removed, and links and pictures the agent adds become plain text. For pictures, the agent only gives a box, a role and a short description: Zenmark makes every file name.
