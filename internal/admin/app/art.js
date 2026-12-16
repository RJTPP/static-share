// The drawings of the app itself.

import { raw } from "./html.js";

// The star on its own, with the parts that its faces and moves need.
export const star = raw(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="60 14 450 290"><clipPath id="clip-star"><path d="M0 -60h560v312H0z"/></clipPath><g clip-path="url(#clip-star)"><g class="s-body"><path stroke="#1A2745" stroke-width="14" stroke-linejoin="round" fill="#FFDA58" d="M146 292C123 261 72 205 73 163C74 121 131 123 178 117C186 116 189 113 194 106C220 68 238 35 266 35C302 35 315 85 339 126C341 130 344 131 350 133C407 148 449 156 443 195C440 218 408 242 374 275L350 303H164Z"/><g transform="rotate(5.5 259 178)"><g class="s-face" fill="#1A2745"><g class="e-open"><circle cx="217" cy="178" r="14.5"/><circle cx="303" cy="178" r="14.5"/></g><g class="e-joy" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round"><path d="M201 184C205 166 229 166 233 184M287 184C291 166 315 166 319 184"/></g><g class="e-shut" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round"><path d="M200 177C206 190 226 190 232 177M286 177C292 190 312 190 318 177"/></g><path class="e-one" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M286 177C292 190 312 190 318 177"/><circle class="e-one" cx="216" cy="178" r="12"/><path class="e-brow" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M199 148Q210 139 224 143M290 137Q304 134 315 144"/><path class="m-smile" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M239 199C247 215 272 215 281 199"/><path class="m-joy" d="M236 196H284C284 226 236 226 236 196Z"/><path class="m-sleep" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M251 207C256 212 264 212 269 207"/><ellipse class="m-o" cx="260" cy="209" rx="10" ry="12"/></g></g></g></g><g class="s-hands"><g stroke="#1A2745" stroke-width="14" stroke-linejoin="round" fill="#FDF2CD"><ellipse cx="148" cy="260" rx="39" ry="32" transform="rotate(-5 148 260)"/><ellipse cx="358" cy="264" rx="40" ry="32" transform="rotate(4 358 264)"/></g></g><g class="s-zzz" fill="none" stroke-linecap="round" stroke-linejoin="round"><path class="z1" stroke-width="13" d="M418 92h38l-38 44h38"/><path class="z2" stroke-width="10" d="M470 34h26l-26 30h26"/></g><g class="s-ask" fill="none" stroke-width="14" stroke-linecap="round"><path d="M424 62c2-34 52-32 50 2-1 22-25 22-25 44M449 134v.5"/></g></svg>`);

// The star over a browser window, for the header.
export const mark = raw(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" aria-hidden="true">
  <rect width="512" height="512" rx="114" fill="#C8DCF8"/>
  <g transform="translate(26 -4) scale(.89)"><g class="s-body"><path stroke="#1A2745" stroke-width="14" stroke-linejoin="round" fill="#FFDA58" d="M146 292C123 261 72 205 73 163C74 121 131 123 178 117C186 116 189 113 194 106C220 68 238 35 266 35C302 35 315 85 339 126C341 130 344 131 350 133C407 148 449 156 443 195C440 218 408 242 374 275L350 303H164Z"/><g transform="rotate(5.5 259 178)"><g class="s-face" fill="#1A2745"><g class="e-open"><circle cx="217" cy="178" r="14.5"/><circle cx="303" cy="178" r="14.5"/></g><g class="e-joy" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round"><path d="M201 184C205 166 229 166 233 184M287 184C291 166 315 166 319 184"/></g><g class="e-shut" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round"><path d="M200 177C206 190 226 190 232 177M286 177C292 190 312 190 318 177"/></g><path class="e-one" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M286 177C292 190 312 190 318 177"/><circle class="e-one" cx="216" cy="178" r="12"/><path class="e-brow" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M199 148Q210 139 224 143M290 137Q304 134 315 144"/><path class="m-smile" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M239 199C247 215 272 215 281 199"/><path class="m-joy" d="M236 196H284C284 226 236 226 236 196Z"/><path class="m-sleep" fill="none" stroke="#1A2745" stroke-width="11" stroke-linecap="round" d="M251 207C256 212 264 212 269 207"/><ellipse class="m-o" cx="260" cy="209" rx="10" ry="12"/></g></g></g></g>
  <path d="M136 236H376C446.2 236 454 243.8 454 314V408C454 478.2 446.2 486 376 486H136C65.8 486 58 478.2 58 408V314C58 243.8 65.8 236 136 236Z" fill="#2E5BB7"/>
  <g fill="#fff"><circle cx="112" cy="281" r="13"/><circle cx="152" cy="281" r="13"/><path d="M136 312H376C424.6 312 430 317.4 430 366V408C430 456.6 424.6 462 376 462H136C87.4 462 82 456.6 82 408V366C82 317.4 87.4 312 136 312Z"/></g>
  <g fill="#C8DCF8"><rect x="122" y="350" width="196" height="24" rx="12"/><rect x="122" y="396" width="122" height="24" rx="12"/></g>
  <g transform="translate(26 -4) scale(.89)"><g class="s-hands"><g stroke="#1A2745" stroke-width="14" stroke-linejoin="round" fill="#FDF2CD"><ellipse cx="148" cy="260" rx="39" ry="32" transform="rotate(-5 148 260)"/><ellipse cx="358" cy="264" rx="40" ry="32" transform="rotate(4 358 264)"/></g></g></g>
</svg>`);

// A laptop with a view, and one with its blind down.
export const view = raw(`<svg class="scene" viewBox="0 0 200 144" aria-hidden="true">
  <rect x="18" y="14" width="164" height="112" rx="14" fill="#c8dcf8"/>
  <circle cx="150" cy="42" r="11" fill="#f8e3a3"/>
  <path d="M18 108q34-34 70-8t94-14v26a14 14 0 0 1-14 14H32a14 14 0 0 1-14-14z" fill="#dcd0f5"/>
  <rect x="18" y="14" width="164" height="112" rx="14" fill="none" stroke="var(--frame)" stroke-width="7"/>
  <rect x="8" y="126" width="184" height="12" rx="6" fill="var(--frame)"/>
</svg>`);

export const blind = raw(`<svg class="scene" viewBox="0 0 200 144" aria-hidden="true">
  <rect x="18" y="14" width="164" height="112" rx="14" fill="#dfd4f5"/>
  <path d="M18 34h164M18 54h164M18 74h164M18 94h164M18 112h164" stroke="#cdbdec" stroke-width="5"/>
  <rect x="18" y="14" width="164" height="112" rx="14" fill="none" stroke="var(--frame)" stroke-width="7"/>
  <rect x="8" y="126" width="184" height="12" rx="6" fill="var(--frame)"/>
</svg>`);
