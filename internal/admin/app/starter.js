// The page that a new site starts with in the editor.

export const starter = (title, heading, text) => `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>${title}</title>
  <style>
    body {
      margin: 0;
      min-height: 100vh;
      display: grid;
      place-content: center;
      gap: 12px;
      padding: 24px;
      text-align: center;
      font: 18px/1.5 system-ui, sans-serif;
      background: #fdf2cd;
      color: #43340a;
    }
    h1 {
      margin: 0;
      font-size: 48px;
      line-height: 1.1;
    }
  </style>
</head>
<body>
  <h1>${heading}</h1>
  <p>${text}</p>
</body>
</html>
`;
