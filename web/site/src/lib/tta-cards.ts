/** Canonical Through the Ages leaders and wonders, matching backend/internal/ttacards. */
export type CardAge = 'A' | 'I' | 'II' | 'III';
export type CardKind = 'leader' | 'wonder';

export type TtaCard = {
  id: string;
  name: string;
  age: CardAge;
  kind: CardKind;
};

export const AGES: readonly CardAge[] = ['A', 'I', 'II', 'III'];

export const TTA_CARDS: readonly TtaCard[] = [
  // Age A leaders
  { id: 'alexander_the_great', name: 'Alexander the Great', age: 'A', kind: 'leader' },
  { id: 'aristotle', name: 'Aristotle', age: 'A', kind: 'leader' },
  { id: 'boudica', name: 'Boudica', age: 'A', kind: 'leader' },
  { id: 'hammurabi', name: 'Hammurabi', age: 'A', kind: 'leader' },
  { id: 'hippocrates', name: 'Hippocrates', age: 'A', kind: 'leader' },
  { id: 'homer', name: 'Homer', age: 'A', kind: 'leader' },
  { id: 'julius_caesar', name: 'Julius Caesar', age: 'A', kind: 'leader' },
  { id: 'moses', name: 'Moses', age: 'A', kind: 'leader' },

  // Age I leaders
  { id: 'christopher_columbus', name: 'Christopher Columbus', age: 'I', kind: 'leader' },
  { id: 'constantine', name: 'Constantine', age: 'I', kind: 'leader' },
  { id: 'frederick_barbarossa', name: 'Frederick Barbarossa', age: 'I', kind: 'leader' },
  { id: 'genghis_khan', name: 'Genghis Khan', age: 'I', kind: 'leader' },
  { id: 'joan_of_arc', name: 'Joan of Arc', age: 'I', kind: 'leader' },
  { id: 'leonardo_da_vinci', name: 'Leonardo da Vinci', age: 'I', kind: 'leader' },
  { id: 'michelangelo', name: 'Michelangelo', age: 'I', kind: 'leader' },
  { id: 'sun_tzu', name: 'Sun Tzu', age: 'I', kind: 'leader' },

  // Age II leaders
  { id: 'catherine_the_great', name: 'Catherine the Great', age: 'II', kind: 'leader' },
  { id: 'isaac_newton', name: 'Isaac Newton', age: 'II', kind: 'leader' },
  { id: 'james_cook', name: 'James Cook', age: 'II', kind: 'leader' },
  { id: 'johann_sebastian_bach', name: 'Johann Sebastian Bach', age: 'II', kind: 'leader' },
  { id: 'maria_theresa', name: 'Maria Theresa', age: 'II', kind: 'leader' },
  { id: 'maximilien_robespierre', name: 'Maximilien Robespierre', age: 'II', kind: 'leader' },
  { id: 'napoleon_bonaparte', name: 'Napoleon Bonaparte', age: 'II', kind: 'leader' },
  { id: 'william_shakespeare', name: 'William Shakespeare', age: 'II', kind: 'leader' },

  // Age III leaders
  { id: 'albert_einstein', name: 'Albert Einstein', age: 'III', kind: 'leader' },
  { id: 'bill_gates', name: 'Bill Gates', age: 'III', kind: 'leader' },
  { id: 'charlie_chaplin', name: 'Charlie Chaplin', age: 'III', kind: 'leader' },
  { id: 'j_robert_oppenheimer', name: 'J. Robert Oppenheimer', age: 'III', kind: 'leader' },
  { id: 'mahatma_gandhi', name: 'Mahatma Gandhi', age: 'III', kind: 'leader' },
  { id: 'nelson_mandela', name: 'Nelson Mandela', age: 'III', kind: 'leader' },
  { id: 'sid_meier', name: 'Sid Meier', age: 'III', kind: 'leader' },
  { id: 'winston_churchill', name: 'Winston Churchill', age: 'III', kind: 'leader' },

  // Age A wonders
  { id: 'acropolis', name: 'Acropolis', age: 'A', kind: 'wonder' },
  { id: 'colossus', name: 'Colossus', age: 'A', kind: 'wonder' },
  { id: 'hanging_gardens', name: 'Hanging Gardens', age: 'A', kind: 'wonder' },
  { id: 'library_of_alexandria', name: 'Library of Alexandria', age: 'A', kind: 'wonder' },
  { id: 'pyramids', name: 'Pyramids', age: 'A', kind: 'wonder' },
  { id: 'stonehenge', name: 'Stonehenge', age: 'A', kind: 'wonder' },

  // Age I wonders
  { id: 'colosseum', name: 'Colosseum', age: 'I', kind: 'wonder' },
  { id: 'forbidden_city', name: 'Forbidden City', age: 'I', kind: 'wonder' },
  { id: 'great_wall', name: 'Great Wall', age: 'I', kind: 'wonder' },
  { id: 'st_peters_basilica', name: "St. Peter's Basilica", age: 'I', kind: 'wonder' },
  { id: 'taj_mahal', name: 'Taj Mahal', age: 'I', kind: 'wonder' },
  { id: 'universitas_carolina', name: 'Universitas Carolina', age: 'I', kind: 'wonder' },

  // Age II wonders
  { id: 'eiffel_tower', name: 'Eiffel Tower', age: 'II', kind: 'wonder' },
  { id: 'harvard_university', name: 'Harvard University', age: 'II', kind: 'wonder' },
  { id: 'kremlin', name: 'Kremlin', age: 'II', kind: 'wonder' },
  { id: 'louvre', name: 'Louvre', age: 'II', kind: 'wonder' },
  { id: 'ocean_liner_service', name: 'Ocean Liner Service', age: 'II', kind: 'wonder' },
  { id: 'transcontinental_railroad', name: 'Transcontinental Railroad', age: 'II', kind: 'wonder' },

  // Age III wonders
  { id: 'fast_food_chains', name: 'Fast Food Chains', age: 'III', kind: 'wonder' },
  { id: 'hollywood', name: 'Hollywood', age: 'III', kind: 'wonder' },
  { id: 'internet', name: 'Internet', age: 'III', kind: 'wonder' },
  { id: 'manhattan_project', name: 'Manhattan Project', age: 'III', kind: 'wonder' },
  { id: 'space_flight', name: 'Space Flight', age: 'III', kind: 'wonder' },
  { id: 'united_nations', name: 'United Nations', age: 'III', kind: 'wonder' },
];

const BY_ID = new Map(TTA_CARDS.map((c) => [c.id, c]));

/** cardById returns the canonical card for id, if known. */
export function cardById(id: string): TtaCard | undefined {
  return BY_ID.get(id);
}

/** cardsFor returns all cards matching kind and age, sorted alphabetically by name. */
export function cardsFor(kind: CardKind, age: CardAge): TtaCard[] {
  return TTA_CARDS.filter((c) => c.kind === kind && c.age === age);
}
