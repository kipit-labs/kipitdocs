// The demo's papers, of made-up companies and people, dated from today. Water, heating, the flat and its insurance are
// the website's: "boiler" finds three of them there too.
import type { Language } from "@/i18n";

import { Page } from "./paper";

/** name is the file's: a scanner's or a phone's leaves the title to the server. */
export type Sample = { name: string; pages: Page[]; photo?: boolean };

/** Words in a paper, and the tag they give. */
export const rules = (lang: Language): [words: string, tag: string][] =>
  lang === "fr"
    ? [["eaux du vallon", "Eau"], ["bulletin de paie", "Travail"], ["laboratoire", "Santé"], ["assurance habitation", "Assurance"], ["avis d'impôt", "Impôts"], ["chaudière", "Logement"], ["relevé de compteur", "Énergie"], ["garantie", "Garantie"]]
    : [["water company", "Water"], ["payslip", "Work"], ["laboratory", "Health"], ["home insurance", "Insurance"], ["council tax", "Taxes"], ["boiler", "Home"], ["meter reading", "Energy"], ["warranty", "Warranty"]];

const GREY = "#6b7078";
const RULE = "#d9dce1";
const LEFT = 48;
const RIGHT = 547;

export function samples(lang: Language, now: Date): Sample[] {
  const say = <T>(en: T, fr: T) => (lang === "fr" ? fr : en);
  const locale = say("en-GB", "fr-FR");
  const money = (n: number) => new Intl.NumberFormat(locale, { style: "currency", currency: say("GBP", "EUR") }).format(n);
  const long = (d: Date) => new Intl.DateTimeFormat(locale, { dateStyle: "long" }).format(d);
  const monthOf = (d: Date) => new Intl.DateTimeFormat(locale, { month: "long", year: "numeric" }).format(d);
  const ago = (days: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - days, 12);
  /** The last day of the month n months back. */
  const monthEnd = (n: number) => new Date(now.getFullYear(), now.getMonth() - n + 1, 0, 12);
  /** The last time that day came. */
  const last = (month: number, day: number) => new Date(now.getFullYear() - (now < new Date(now.getFullYear(), month - 1, day + 1) ? 1 : 0), month - 1, day, 12);
  const home = ["Nora Belval", say("14 Linden Row", "14 allée des Tilleuls"), say("Northmere", "Valbourg")];

  /** A letterhead: a band, a sign, who it is from and where they are. */
  const letter = (name: string, place: string, color: string, sign: (p: Page) => void, band = true) => {
    const p = new Page();
    if (band) p.box(0, 0, 595, 8, color);
    sign(p);
    return p.text(92, 58, name, { size: 17, font: "bold", color }).text(92, 74, place, { size: 9, color: GREY });
  };
  const title = (p: Page, y: number, text: string, color: string, about: string[]) =>
    p.text(LEFT, y, text, { size: 20, font: "bold", color }).lines(LEFT, y + 20, about, { color: GREY });
  /** Rows of a label and its amount under a heading, the last one the total. */
  const table = (p: Page, y: number, heads: [string, string], rows: [string, string][], color: string) => {
    p.box(LEFT, y - 15, RIGHT - LEFT, 23, color).text(LEFT + 10, y, heads[0], { font: "bold", color: "#ffffff" });
    p.text(RIGHT - 10, y, heads[1], { font: "bold", color: "#ffffff", right: true });
    rows.forEach(([label, amount], i) => {
      const at = y + 27 + i * 25;
      const total = i === rows.length - 1;
      if (total) p.box(LEFT, at - 16, RIGHT - LEFT, 25, "#f0f2f6");
      else p.box(LEFT, at + 9, RIGHT - LEFT, 0.7, RULE);
      const style = { font: total ? ("bold" as const) : ("sans" as const), size: total ? 11 : 10 };
      p.text(LEFT + 10, at, label, style).text(RIGHT - 10, at, amount, { ...style, right: true });
    });
    return y + 27 + rows.length * 25;
  };
  const foot = (p: Page, text: string) => p.box(LEFT, 785, RIGHT - LEFT, 0.7, RULE).text(LEFT, 802, text, { size: 8, color: GREY });

  const water = () => {
    const blue = "#1769aa";
    const p = letter(say("Northfield Water Company", "Eaux du Vallon"), say("2 Reservoir Lane, Northmere", "2 rue du Réservoir, Valbourg"), blue, (o) =>
      o.disc(66, 62, 13, blue).shape([[54.5, 56], [66, 34], [77.5, 56]], blue));
    p.lines(360, 120, home);
    title(p, 205, say("Invoice 48-120", "Facture 48-120"), blue, [say(`Date: ${long(ago(9))}`, `Date : ${long(ago(9))}`), say("Customer number: 70 331 482", "Numéro client : 70 331 482")]);
    const y = table(p, 275, [say("Your water", "Votre eau"), say("Amount", "Montant")], [
      [say("Standing charge, six months", "Abonnement, six mois"), money(24.6)],
      [say("Drinking water, 47 m³", "Eau potable, 47 m³"), money(98.7)],
      [say("Waste water, 47 m³", "Assainissement, 47 m³"), money(61.1)],
      [say("Total to pay", "Total à payer"), money(184.4)],
    ], blue);
    p.lines(LEFT, y + 25, [
      say("The amount is taken from your account on the 5th of next month.", "Le montant sera prélevé sur votre compte le 5 du mois prochain."),
      say("You used 4 m³ less than in the same months last year.", "Vous avez consommé 4 m³ de moins que sur la même période l'an dernier."),
    ]);
    // Six months of use.
    p.text(LEFT, y + 85, say("Your use, month by month (m³)", "Votre consommation, mois par mois (m³)"), { font: "bold" });
    [8, 7, 9, 8, 6, 9].forEach((n, i) => p.box(LEFT + i * 60, y + 190 - n * 9, 38, n * 9, i === 5 ? blue : "#a9cbe6").text(LEFT + 15 + i * 60, y + 206, String(n), { size: 9, color: GREY }));
    return foot(p, say("Leaking pipe? Call 0800 000 000, day and night.", "Une fuite ? Appelez le 0800 000 000, jour et nuit."));
  };

  const heating = () => {
    const red = "#b5452c";
    const p = letter(say("Martin Heating", "Chauffage Martin"), say("Boilers, radiators, hot water", "Chaudières, radiateurs, eau chaude"), red, (o) =>
      o.shape([[66, 34], [80, 60], [73, 75], [59, 75], [52, 60]], red).shape([[66, 53], [72, 65], [66, 73], [60, 65]], "#f6c9a8"));
    p.lines(360, 120, home);
    title(p, 205, say("Invoice 2207", "Facture 2207"), red, [say(`Visit on ${long(ago(24))}`, `Passage du ${long(ago(24))}`)]);
    const y = table(p, 262, [say("Work done", "Travaux"), say("Amount", "Montant")], [
      [say("Yearly service of the boiler", "Entretien annuel de la chaudière"), money(68)],
      [say("Filter changed", "Filtre changé"), money(15)],
      [say("Travel", "Déplacement"), money(12)],
      [say("Paid by card", "Payé par carte"), money(95)],
    ], red);
    p.lines(LEFT, y + 28, [
      say("Pressure 1.5 bar, flue clear, no carbon monoxide found.", "Pression 1,5 bar, conduit dégagé, aucune trace de monoxyde de carbone."),
      say("Next service in twelve months.", "Prochain entretien dans douze mois."),
    ]);
    return foot(p, say("Keep this paper: your insurer may ask for it.", "Gardez ce papier : votre assureur peut vous le demander."));
  };

  const payslip = (date: Date, hours: number) => {
    const ink = "#2f3e46";
    const gross = 2480 + hours * 21;
    const kept = [gross * 0.082, gross * 0.069, gross * 0.031].map((n) => Math.round(n * 100) / 100);
    const p = letter("Atelier Corvane", say("Joinery and furniture, 8 Mill Yard, Northmere", "Menuiserie et mobilier, 8 cour du Moulin, Valbourg"), ink, (o) =>
      o.box(52, 38, 28, 34, ink).shape([[52, 72], [80, 38], [80, 72]], "#84a98c"));
    title(p, 125, say("Payslip", "Bulletin de paie"), ink, [say(`Paid on ${long(date)}`, `Payé le ${long(date)}`)]);
    p.lines(360, 125, [...home, say("Workshop manager", "Responsable d'atelier")]);
    const y = table(p, 215, [monthOf(date), say("Amount", "Montant")], [
      [say("Basic pay", "Salaire de base"), money(2480)],
      [say(`Extra hours: ${hours}`, `Heures supplémentaires : ${hours}`), money(hours * 21)],
      [say("Pension", "Retraite"), `-${money(kept[0])}`],
      [say("Health cover", "Mutuelle et santé"), `-${money(kept[1])}`],
      [say("Unemployment", "Chômage"), `-${money(kept[2])}`],
      [say("Net pay", "Net à payer"), money(gross - kept[0] - kept[1] - kept[2])],
    ], ink);
    p.lines(LEFT, y + 30, [say("Days off left: 11.5", "Congés restants : 11,5 jours"), say("Paid by transfer to the account ending in 418.", "Virement sur le compte finissant par 418.")]);
    return foot(p, say("Keep this paper with no time limit.", "À conserver sans limitation de durée."));
  };

  const contract = () => {
    const ink = "#1f2430";
    const start = ago(486);
    const serif = { font: "serif" as const, size: 11.5, step: 17 };
    const heading = (p: Page, y: number, text: string) => p.text(LEFT, y, text, { size: 12, font: "bold", color: ink });
    const p = new Page().text(LEFT, 80, say("Rental contract", "Contrat de location"), { size: 26, font: "bold", color: ink });
    p.text(LEFT, 102, say("Unfurnished flat, main home", "Appartement vide, résidence principale"), { color: GREY }).box(LEFT, 118, RIGHT - LEFT, 1.5, ink);
    heading(p, 150, say("Between", "Entre"));
    p.lines(LEFT, 170, [say("Odile Marchetal, the landlord, 3 Quay Street, Northmere", "Odile Marchetal, bailleresse, 3 rue du Quai, Valbourg"), say("and Nora Belval, the tenant.", "et Nora Belval, locataire.")], serif);
    heading(p, 226, say("1. The flat", "1. Le logement"));
    p.lines(LEFT, 246, [
      say("14 Linden Row, Northmere, second floor: two rooms, a kitchen and a bathroom,", "14 allée des Tilleuls, Valbourg, deuxième étage : deux pièces, une cuisine et une"),
      say("48 square metres, with a cellar.", "salle de bains, 48 mètres carrés, avec une cave."),
    ], serif);
    heading(p, 302, say("2. Length", "2. Durée"));
    p.lines(LEFT, 322, [say(`The contract starts on ${long(start)} and runs for three years.`, `Le contrat commence le ${long(start)} et dure trois ans.`), say("The tenant can leave with one month's notice.", "Le locataire peut partir avec un préavis d'un mois.")], serif);
    heading(p, 378, say("3. Rent", "3. Loyer"));
    p.lines(LEFT, 398, [
      say(`The rent is ${money(720)} a month, and ${money(65)} for the shared costs of the building,`, `Le loyer est de ${money(720)} par mois, plus ${money(65)} de charges pour l'immeuble,`),
      say(`due on the 2nd. The deposit is ${money(720)}.`, `à payer le 2. La caution est de ${money(720)}.`),
    ], serif);
    heading(p, 454, say("4. Upkeep", "4. Entretien"));
    p.lines(LEFT, 474, [
      say("The tenant has the boiler serviced once a year and keeps the proof of it.", "Le locataire fait entretenir la chaudière une fois par an et en garde la preuve."),
      say("Larger repairs are the landlord's.", "Les grosses réparations sont à la charge de la bailleresse."),
    ], serif);
    p.text(RIGHT, 802, say("Page 1 of 2", "Page 1 sur 2"), { size: 8, color: GREY, right: true });

    const q = new Page();
    heading(q, 80, say("5. What is in the flat", "5. État des lieux"));
    q.lines(LEFT, 100, [
      say("Walls repainted, parquet waxed, windows with double glazing.", "Murs repeints, parquet ciré, fenêtres en double vitrage."),
      say("One key to the building, two to the flat, one to the cellar.", "Une clé de l'immeuble, deux de l'appartement, une de la cave."),
    ], serif);
    heading(q, 156, say("6. Signed by both", "6. Signatures"));
    q.lines(LEFT, 176, [say("In two copies, one for each.", "En deux exemplaires, un pour chacune.")], serif);
    // Two signatures.
    for (const [x, bend] of [[70, 9], [330, 13]]) {
      const top = Array.from({ length: 60 }, (_, i): [number, number] => [x + i * 2.2, 240 + Math.sin(i / 3.1) * bend + Math.sin(i / 1.3) * 5]);
      q.shape([...top, ...top.map(([a, b]): [number, number] => [a + 0.6, b + 1.5]).reverse()], "#2b3f8f");
    }
    q.text(LEFT + 22, 275, say("The landlord", "La bailleresse"), { color: GREY }).text(330, 275, say("The tenant", "La locataire"), { color: GREY });
    q.text(RIGHT, 802, say("Page 2 of 2", "Page 2 sur 2"), { size: 8, color: GREY, right: true });
    return [p, q];
  };

  const insurance = () => {
    const green = "#1f7a5c";
    const p = letter(say("Ormelle Insurance", "Ormelle Assurances"), say("Customer 5510-7742", "Client 5510-7742"), green, (o) => o.shape([[66, 34], [82, 41], [79, 62], [66, 76], [53, 62], [50, 41]], green).disc(66, 53, 6, "#ffffff"));
    p.lines(360, 120, home);
    title(p, 205, say("Certificate of home insurance", "Attestation d'assurance habitation"), green, [long(ago(118))]);
    p.lines(LEFT, 270, [
      say("We certify that Nora Belval is covered for the flat at 14 Linden Row, Northmere,", "Nous attestons que Nora Belval est assurée pour l'appartement du 14 allée des Tilleuls,"),
      say("for twelve months from the date of this letter.", "à Valbourg, pendant douze mois à compter de ce jour."),
    ], { size: 11, step: 17 });
    p.text(LEFT, 335, say("What is covered", "Ce qui est couvert"), { size: 13, font: "bold", color: green });
    [say("Fire and smoke", "Incendie et fumées"), say("Water damage, leaks from the boiler included", "Dégâts des eaux, fuites de la chaudière comprises"), say("Theft, up to ", "Vol, jusqu'à ") + money(8000), say("Harm done to the neighbours", "Dommages causés aux voisins")].forEach((t, i) =>
      p.disc(LEFT + 6, 356 + i * 24, 4, green).text(LEFT + 20, 360 + i * 24, t, { size: 11 }));
    p.box(LEFT, 470, RIGHT - LEFT, 50, "#e8f3ee").text(LEFT + 14, 500, say(`Yearly price: ${money(142.8)}, in twelve payments`, `Prix annuel : ${money(142.8)}, en douze fois`), { size: 12, font: "bold", color: green });
    return foot(p, say("To declare damage: within five days, by letter or from your account.", "Pour déclarer un sinistre : sous cinq jours, par lettre ou depuis votre espace client."));
  };

  const tax = () => {
    const navy = "#27346b";
    const p = letter(say("Northmere Council", "Centre des impôts de Valbourg"), say("Finance office, Town Hall Square", "1 place de l'Hôtel-de-Ville"), navy, (o) =>
      o.shape([[50, 48], [66, 34], [82, 48]], navy).box(52, 68, 28, 5, navy).box(54, 50, 5, 16, navy).box(63.5, 50, 5, 16, navy).box(73, 50, 5, 16, navy), false);
    const date = say(last(3, 12), last(9, 5));
    p.lines(360, 120, home);
    title(p, 205, say("Council tax bill", "Avis d'impôt sur le revenu"), navy, [long(date), say("Reference: 31 004 882", "Référence : 31 004 882")]);
    const y = table(p, 275, [say("Band C", "Une part"), say("Amount", "Montant")], [
      [say("Tax for the year", "Impôt sur les revenus de l'année passée"), money(say(1386, 1812))],
      [say("Reduction, one adult", "Déjà prélevé sur vos salaires"), `-${money(say(346.5, 1764))}`],
      [say("Left to pay", "Reste à payer"), money(say(1039.5, 48))],
    ], navy);
    p.lines(LEFT, y + 28, [say("In ten monthly payments, by direct debit.", "Le solde sera prélevé sur votre compte le 25 du mois."), say("Something changed at home? Tell us within 21 days.", "Un changement de situation ? Signalez-le sous 60 jours.")]);
    return foot(p, say("This is a made-up bill, for a demo.", "Ceci est un avis inventé, pour une démo."));
  };

  const lab = () => {
    const teal = "#0f766e";
    const p = letter(say("Vernelle Laboratory", "Laboratoire Vernelle"), say("Medical tests, 21 Station Road, Northmere", "Analyses médicales, 21 rue de la Gare, Valbourg"), teal, (o) => o.disc(66, 55, 18, teal).box(62.5, 44, 7, 22, "#ffffff").box(55, 51.5, 22, 7, "#ffffff"));
    title(p, 130, say("Blood test results", "Résultats de la prise de sang"), teal, [say(`Sample taken on ${long(ago(52))} at 8:10`, `Prélèvement du ${long(ago(52))} à 8 h 10`)]);
    p.lines(400, 130, [home[0], say("Asked by Dr. Ilvane", "Demandé par la Dre Ilvane")]);
    const y = table(p, 200, [say("Measured", "Mesuré"), say("Result", "Résultat")], [
      [say("Haemoglobin (12 to 16)", "Hémoglobine (12 à 16)"), "13.6 g/dL"],
      [say("Iron stores, ferritin (15 to 150)", "Réserves de fer, ferritine (15 à 150)"), "41 μg/L"],
      [say("Fasting glucose (0.7 to 1.1)", "Glycémie à jeun (0,7 à 1,1)"), "0.88 g/L"],
      [say("Cholesterol, total (under 2)", "Cholestérol total (moins de 2)"), "1.74 g/L"],
      [say("Vitamin D (30 to 60)", "Vitamine D (30 à 60)"), "34 ng/mL"],
    ].map(([label, value]): [string, string] => [label, say(value, value.replace(".", ","))]), teal);
    p.text(LEFT, y + 28, say("All results are within the usual range.", "Tous les résultats sont dans les valeurs habituelles."));
    return foot(p, say("Results are given to the patient and their doctor alone.", "Résultats remis à la patiente et à sa médecin uniquement."));
  };

  const energy = () => {
    const amber = "#b45309";
    const p = letter(say("Elvane Energy", "Elvane Énergie"), say("Electricity from wind and sun", "Électricité du vent et du soleil"), amber, (o) => o.disc(66, 55, 18, "#fbbf24").shape([[69, 40], [57, 58], [65, 58], [62, 71], [75, 52], [67, 52]], "#ffffff"));
    p.lines(360, 120, home);
    title(p, 205, say("Statement for two months", "Relevé de deux mois"), amber, [long(ago(37)), say("Meter reading: 18,204 kWh", "Relevé de compteur : 18 204 kWh")]);
    const y = table(p, 275, [say("Your electricity", "Votre électricité"), say("Amount", "Montant")], [
      [say("Standing charge", "Abonnement"), money(22.4)],
      [say("Off-peak, 164 kWh", "Heures creuses, 164 kWh"), money(27.06)],
      [say("Peak, 139 kWh", "Heures pleines, 139 kWh"), money(31.55)],
      [say("Paid by direct debit", "Prélevé sur votre compte"), money(81.01)],
    ], amber);
    p.text(LEFT, y + 28, say("Running the washing machine at night would save about 4% a year.", "Lancer le lave-linge la nuit ferait gagner environ 4 % par an."));
    return foot(p, say("Contract without commitment.", "Contrat sans engagement."));
  };

  const washer = () => {
    const plum = "#7c3a6d";
    const p = letter(say("Tavelle Home Store", "Maison Tavelle"), say("5 Market Square, Northmere", "5 place du Marché, Valbourg"), plum, (o) => o.box(50, 38, 32, 34, plum).disc(66, 57, 10, "#ffffff").disc(66, 57, 6, "#d8b4cf"));
    title(p, 130, say("Invoice T-90417", "Facture T-90417"), plum, [long(ago(233))]);
    p.lines(400, 130, home);
    const y = table(p, 215, [say("Bought", "Achat"), say("Amount", "Montant")], [
      [say("Washing machine Brisa 8 kg, serial number BR8-204417", "Lave-linge Brisa 8 kg, numéro de série BR8-204417"), money(429)],
      [say("Delivery and installation", "Livraison et installation"), money(35)],
      [say("Old machine taken away", "Reprise de l'ancien"), money(0)],
      [say("Paid by card", "Payé par carte"), money(464)],
    ], plum);
    p.box(LEFT, y + 14, RIGHT - LEFT, 56, "#f6edf4").text(LEFT + 14, y + 37, say("Two-year warranty", "Garantie de deux ans"), { size: 13, font: "bold", color: plum });
    p.text(LEFT + 14, y + 55, say("Parts, labour and travel. Bring this invoice.", "Pièces, main-d'œuvre et déplacement. Présentez cette facture."));
    return foot(p, say("You can bring it back within 14 days.", "Retour possible sous 14 jours."));
  };

  const receipt = () => {
    const p = new Page(250, 400).box(0, 0, 250, 400, "#fbfaf6");
    const mono = { font: "mono" as const, size: 11 };
    const wide = (left: string, right: string) => left + " ".repeat(Math.max(1, 32 - left.length - right.length)) + right;
    p.text(48, 40, say("MALOU GROCERY", "EPICERIE MALOU"), { font: "mono", size: 17 }).text(48, 58, say("9 Linden Row, Northmere", "9 allée des Tilleuls"), mono);
    const amount = (n: number) => n.toFixed(2).replace(".", say(".", ","));
    const rows: [string, number][] = [[say("Sourdough bread", "Pain au levain"), 3.4], [say("Eggs x12", "Oeufs x12"), 3.9], [say("Leeks 1.2 kg", "Poireaux 1,2 kg"), 2.88], [say("Goat cheese", "Fromage de chevre"), 4.15], [say("Coffee beans", "Cafe en grains"), 7.6], [say("Clementines", "Clementines"), 3.27]];
    rows.forEach(([label, n], i) => p.text(20, 92 + i * 19, wide(label, amount(n)), mono));
    p.text(20, 216, "-".repeat(32), mono).text(20, 238, wide("TOTAL", amount(rows.reduce((sum, [, n]) => sum + n, 0))), mono);
    p.text(20, 258, say("Paid by card", "Paye par carte"), mono).text(20, 290, `${new Intl.DateTimeFormat("en-GB").format(ago(2))}  18:42`, mono);
    p.text(20, 322, say("Thank you, see you soon", "Merci, a bientot"), mono);
    for (let i = 0, x = 45; x < 200; i++, x += 2 + ((i * 7) % 4)) p.box(x, 338, 1 + ((i * 5) % 3) * 0.6, 34, "#26282c");
    return p;
  };

  const notes = () => {
    const p = new Page(300, 400).box(0, 0, 300, 400, "#fdf6d8");
    for (let y = 62; y < 390; y += 30) p.box(0, y, 300, 0.8, "#c9d6ea");
    p.box(38, 0, 1, 400, "#e7a9a9");
    const hand = { font: "hand" as const, color: "#23346e" };
    p.text(50, 56, say("Garage, the van", "Garage, la camionnette"), { ...hand, size: 21 });
    return p.lines(50, 86, [
      say("brake pads: 8,000 km left", "plaquettes : encore 8 000 km"),
      say("tyre pressure 2.4 front", "pneus avant : 2,4 bars"),
      say("odd noise in 3rd gear?", "drôle de bruit en 3e ?"),
      say("ask for a second quote", "demander un autre avis"),
      "",
      say("call back Thursday", "rappeler jeudi"),
    ], { ...hand, size: 18, step: 30 });
  };

  return [
    { name: "scan_0007.pdf", pages: [water()] },
    { name: "scan_0006.pdf", pages: [heating()] },
    { name: say("Payslip ", "Paie ") + `${monthOf(monthEnd(1))}.pdf`, pages: [payslip(monthEnd(1), 6)] },
    { name: say("Payslip ", "Paie ") + `${monthOf(monthEnd(2))}.pdf`, pages: [payslip(monthEnd(2), 3)] },
    { name: say("Rental contract.pdf", "Contrat de location.pdf"), pages: contract() },
    { name: "scan_0003.pdf", pages: [insurance()] },
    { name: say("Council tax.pdf", "Impôt sur le revenu.pdf"), pages: [tax()] },
    { name: say("Blood tests.pdf", "Prise de sang.pdf"), pages: [lab()] },
    { name: "scan_0005.pdf", pages: [energy()] },
    { name: "scan_0002.pdf", pages: [washer()] },
    { name: "IMG_4127.jpg", pages: [receipt()], photo: true },
    { name: say("Notes from the garage.jpg", "Notes du garage.jpg"), pages: [notes()], photo: true },
  ];
}
