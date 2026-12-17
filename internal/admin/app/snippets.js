// The examples in the help of the template editor, by the part they belong to and the name of their
// text in the words file. This has to stay JSON after "export default": a test tries every example.
export default {
  "page": {
    "show": "<h1>{{title}}</h1>",
    "some": "{{#photo}}<img src=\"{{photo}}\" alt=\"\">{{/photo}}",
    "none": "{{^photo}}<p>No photo yet</p>{{/photo}}",
    "long": "<p>{{text.lines}}</p>",
    "date": "{{date.full}}",
    "link": "<a href=\"{{site.href}}\">{{site}}</a>",
    "list": "{{#steps}}<ul>{{#steps.items}}<li>{{line}}</li>{{/steps.items}}</ul>{{/steps}}",
    "rows": "{{#links}}{{#links.items}}<a href=\"{{url.href}}\">{{label}}</a>{{/links.items}}{{/links}}"
  },
  "style": {
    "colours": ".plain { --bg: #f4f1fd; --ink: #2c2350; }",
    "one": ".plain h1 { font-size: 48px; }",
    "every": "h1 { font-weight: 800; }",
    "wide": "@media (min-width: 800px) { main { max-width: 900px; } }"
  },
  "questions": {
    "question": "{ \"key\": \"title\", \"label\": \"Title\", \"type\": \"text\", \"max\": 60, \"required\": true, \"sample\": \"Hello\" }",
    "types": "",
    "choice": "{ \"key\": \"size\", \"label\": \"Size\", \"type\": \"choice\", \"options\": [[\"s\", \"Small\"], [\"l\", \"Large\"]], \"sample\": \"s\" }",
    "parts": "{ \"key\": \"links\", \"type\": \"rows\", \"item\": \"Link\", \"max\": 10, \"cols\": [{ \"key\": \"label\", \"label\": \"Name\", \"type\": \"text\", \"need\": true }, { \"key\": \"url\", \"label\": \"Address\", \"type\": \"url\", \"need\": true }] }",
    "asked": "{ \"key\": \"site\", \"label\": \"Website\", \"type\": \"url\", \"if\": \"title\", \"half\": true }",
    "group": "{ \"name\": \"More\", \"questions\": [{ \"key\": \"date\", \"label\": \"Date\", \"type\": \"date\" }] }",
    "designs": "\"styles\": [[\"plain\", \"Plain\"], [\"dark\", \"Dark\"]]"
  }
};
