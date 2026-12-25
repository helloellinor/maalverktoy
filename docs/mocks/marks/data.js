// Made-up books, authors, words and dates. No line here is from a real
// book: this repository is public.
const BOOKS = [
  { id: "fyr", title: "Fyrvaktaren si dotter", by: "Ingvild Straumnes",
    f: "f2", lang: "nn" },
  { id: "tol", title: "Handbok for tolmodige", by: "Odd Kvernmo",
    f: "f0", lang: "nn" },
  { id: "cup", title: "On Mending Things", by: "example.org",
    f: "f5", lang: "en" },
];
const MARKS = [
  { id: 1, book: "fyr", n: 1, part: "Kapittel 1", at: "s. 9",
    day: "I dag", text: "Havet lyer lenge før det svarar.",
    note: "Slik er far òg." },
  { id: 2, book: "fyr", n: 2, part: "Kapittel 3", at: "s. 41",
    day: "I dag", card: true,
    text: "Ho talde trappestega kvar kveld, i tilfelle eitt av dei " +
      "hadde gått ut." },
  { id: 3, book: "tol", n: 4, part: "Lim", at: "s. 17",
    day: "I dag", text: "Lim tørkar i sitt eige tempo. Gå og kok kaffi.",
    note: "Gjeld brev òg." },
  { id: 4, book: "tol", n: 3, part: "Stolar", at: "s. 52",
    day: "20. desember",
    text: "Ein stol er ferdig når ingen lenger spør om han er det." },
  { id: 5, book: "cup", n: 1, part: "", at: "", day: "20. desember",
    text: "A mended cup remembers both its lives.",
    note: "Kva heiter dette på norsk?" },
  { id: 6, book: "fyr", n: 1, part: "Kapittel 4", at: "s. 58",
    day: "18. desember",
    text: "Ljoset var tent. Nokon måtte ha vore glad i skip." },
];
