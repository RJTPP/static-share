# Using StaticShare

Once [setup](./INSTALL.md) is complete, you can do everything from the owner’s page in your browser. Start with [a file](#publish-your-first-site) or [a template](#start-with-a-template).

## Publish your first site

For a quick test, save the following as a plain text file named `index.html`. Open it in your browser first. You should see **See you by the lake**.

```html
<!doctype html>
<html lang="en">
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Weekend plans</title>
  <h1>See you by the lake</h1>
  <p>Meet at the south pier on Friday at 4 pm.</p>
</html>
```

1. Choose **New site → Upload a site** and select the file.
2. Check the preview. Give the site a name you’ll recognise in **Sites**. This name is for you. The HTML sets the title visitors see.
3. Leave **Readable link** blank for a random link. Choose [who can open it](#choose-who-can-open-it).
4. Choose **Create site**. If the checks pass, the site goes live. If you see a warning, [check the files](#upload-a-site-with-several-files) before publishing.
5. Choose **Copy link** and try it in a private window. Check the title and meeting time. If you set a password or question, try unlocking the page too.

**Working from the clipboard?** Choose **New site → Paste your code**, paste the HTML and check the preview. Choose **Next**, set the name and access options, then choose **Publish**.

For a local installation, open the link on the same computer. To send it to someone else, [install on a server](./INSTALL.md#install-it-on-a-server) with an address they can reach.

## Upload a site with several files

Put the finished pages, pictures, scripts and styles in one ZIP. For a site made with a build tool, zip the contents of its output folder. Here’s an example of what you should see when you open the ZIP.

```text
index.html
style.css
photos/
  lake.jpg
```

Use `photos/lake.jpg` in `index.html` to show that picture. Upload the ZIP using the same steps as for a single file.

| What you see | What to do |
| --- | --- |
| A missing file | Check the spelling and capitalisation of the path, include the file and upload the corrected ZIP. |
| A path starting with `/` | Choose **Fix links for me** when offered. It changes eligible HTML and CSS links to relative paths. Check any remaining JavaScript paths yourself. |
| A page looks right but a button fails | Try it from the shared link. The checker can miss paths that a script builds when you click. |

Use **Publish anyway** only if you understand the remaining warnings. To check a live site later, open **Sites**, choose the site and select **Files → Check links**.

## Start with a template

![Example designs for a birthday, trip, portfolio and dinner invitation](./images/templates.webp)

1. Choose **New site → Use a template**. For the weekend example, choose **Trip**.
2. Pick a design, fill in the dates and add the plans for each day. Check both **Phone** and **Computer** previews.
3. Add your own photos wherever you see an example picture. Your first own photo clears the examples from a list. Drawings you leave in are published with the site. The **Example** mark shows only while you edit.
4. Choose **Next**, give the site a name, set the link and access options, then choose **Publish**.

If the page says the draft was saved, return in the same browser on the same device to continue. If it says it can’t save the draft, keep the tab open until you finish. **Start over** restores the example.

## Share a link or QR code

Open **Sites** and select the site by name. You can also copy its link directly from the row.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./images/sites-dark.webp">
  <img src="./images/sites-light.webp" alt="Sites list with example access settings, open counts and a copy button at the right of each live site.">
</picture>

- **Copy link** puts the visitor address on your clipboard. Send that address instead of the owner page you’re looking at.
- **QR code → Download** saves a PNG. Scan it with a phone before printing.
- **Link** lets you set a readable ending such as `lake-weekend`. Use 3 to 40 lowercase letters, digits or hyphens. The readable link forwards to the permanent one.

### Choose who can open it

Under **Who can open it**, choose **Anyone with the link**, **With a password** or **With a question**. A password must match exactly, capitals too. One that you set before version 0.2.0 ignores capitals until you set it again. For a question, visitors see the prompt and type the answer. “Rome” and “rome” are both right, unless you turn on **Capitals must match**. Extra spaces never matter. Keep a copy of the password or answer. You can replace it later, but you can’t read it back.

After 10 wrong answers, a visitor has to wait 15 minutes. While somebody is trying out lots of answers on a site, one wrong answer is enough. If someone you know is locked out, open **Who can open it** and choose **Let everyone try again**.

These options keep casual visitors out. Keep sensitive files elsewhere.

| If you want to… | Do this |
| --- | --- |
| Pause sharing | Switch **Live** off. Turn it back on to use the same link again. |
| Rename a readable link | Open **Link** and change the ending. Anyone who saved the permanent address can still use it. |
| Retire a link | Choose **Link → Make a new link**. Leave the option to remove the readable link selected if the old audience knows it. Change any password or answer they know, then send the new link and replace printed QR codes. |

## Update a site without changing its link

Choose the site in **Sites**. Before a major change, use **Files → Download ZIP** to keep a copy of the published files.

- **Change a template answer.** Choose **Edit answers**, update the meeting time and select **Publish changes**. Everyone with the link can see the new time when they reload.
- **Edit an uploaded page.** Open **Files**, select a text file, edit it, check the preview and choose **Publish changes**.
- **Replace the whole site.** Under **Files → Replace all files**, choose the new HTML or ZIP. A clean replacement goes live immediately. If this was a template site, uploading files replaces the template and you’ll lose **Edit answers** for that version.

If you picked the wrong files, choose **Undo** while the confirmation is still visible. It restores the previous version. For an older change, use your saved copy.

## Understand opens

On **Home**, choose **7 days**, **30 days** or **3 months** to compare with the previous period. **By site** shows how much each site contributed. The **Sites** list always shows the last seven days.

An open counts an arrival from outside the site. Someone who unlocks a page and then browses three more pages adds one open. A later visit can count again. The total doesn’t tell you how many different people visited. Owner previews and recognised automated link previews are excluded.

## Make or import a template

A site ZIP publishes finished pages. A template ZIP adds a reusable form to **Templates**. Only import templates from people you trust, because they can run code.

- **Adapt a built-in design.** Under **Templates**, open its menu and choose **Make a copy**. The copy opens in the editor. You can find it again under **Yours**. Existing sites keep their own template and answers.
- **Import a ZIP.** Choose **Templates → Add template** and select the template ZIP (up to 20 MB). It should contain `template.json`, `index.html` and `style.css`. To see a working example, choose **Download** from a template’s menu.
- **Write your own.** Choose **Add template → Open editor**. **Questions** defines the form, **Page** places the answers in HTML and **Style** controls appearance. For example, a question with the key `title` can appear as `<h1>{{title}}</h1>`. Check the preview and save. **Help** next to the three parts shows examples that you can copy. **Copy instructions** gives you the format to share with an AI assistant.

See the [template format](./DESIGN.md#71-what-a-template-is) for question types and optional files.
