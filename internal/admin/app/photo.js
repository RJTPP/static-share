// Makes a photo small enough for a website. Drawing it again also leaves out where it was taken.

const longest = 2000; // pixels, on the longer side

// shrink returns a Blob and the end of its file name, or throws for a file that is no picture.
export async function shrink(file) {
  const image = await createImageBitmap(file);
  const scale = Math.min(1, longest / Math.max(image.width, image.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(image.width * scale));
  canvas.height = Math.max(1, Math.round(image.height * scale));
  const pen = canvas.getContext("2d", { willReadFrequently: true });
  pen.imageSmoothingQuality = "high";
  pen.drawImage(image, 0, 0, canvas.width, canvas.height);
  // Only a picture with see-through parts needs a PNG, which is much larger.
  const clear = !/jpe?g/i.test(file.type) && pen.getImageData(0, 0, canvas.width, canvas.height).data.some((value, i) => i % 4 === 3 && value < 250);
  const type = clear ? "image/png" : "image/jpeg";
  const blob = await new Promise((done) => { canvas.toBlob(done, type, 0.86); });
  if (!blob) throw new Error("no picture");
  return { blob, ending: clear ? "png" : "jpg" };
}

// newName makes a name for a photo that no other has.
export const newName = (ending) => `photos/${[...crypto.getRandomValues(new Uint8Array(6))].map((n) => n.toString(16).padStart(2, "0")).join("")}.${ending}`;
