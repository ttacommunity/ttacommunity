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
  // Age A leaders (12)
  { id: 'alexander_the_great', name: 'Alexander the Great', age: 'A', kind: 'leader' },
  { id: 'aristotle', name: 'Aristotle', age: 'A', kind: 'leader' },
  { id: 'ashoka', name: 'Ashoka', age: 'A', kind: 'leader' },
  { id: 'boudica', name: 'Boudica', age: 'A', kind: 'leader' },
  { id: 'cleopatra', name: 'Cleopatra', age: 'A', kind: 'leader' },
  { id: 'confucius', name: 'Confucius', age: 'A', kind: 'leader' },
  { id: 'hammurabi', name: 'Hammurabi', age: 'A', kind: 'leader' },
  { id: 'hippocrates', name: 'Hippocrates', age: 'A', kind: 'leader' },
  { id: 'homer', name: 'Homer', age: 'A', kind: 'leader' },
  { id: 'julius_caesar', name: 'Julius Caesar', age: 'A', kind: 'leader' },
  { id: 'moses', name: 'Moses', age: 'A', kind: 'leader' },
  { id: 'sun_tzu', name: 'Sun Tzu', age: 'A', kind: 'leader' },

  // Age I leaders (12)
  { id: 'christopher_columbus', name: 'Christopher Columbus', age: 'I', kind: 'leader' },
  { id: 'eleanor_of_aquitaine', name: 'Eleanor of Aquitaine', age: 'I', kind: 'leader' },
  { id: 'frederick_barbarossa', name: 'Frederick Barbarossa', age: 'I', kind: 'leader' },
  { id: 'genghis_khan', name: 'Genghis Khan', age: 'I', kind: 'leader' },
  { id: 'isabella_of_castile', name: 'Isabella of Castile', age: 'I', kind: 'leader' },
  { id: 'jan_zizka', name: 'Jan Žižka', age: 'I', kind: 'leader' },
  { id: 'joan_of_arc', name: 'Joan of Arc', age: 'I', kind: 'leader' },
  { id: 'johannes_gutenberg', name: 'Johannes Gutenberg', age: 'I', kind: 'leader' },
  { id: 'leonardo_da_vinci', name: 'Leonardo da Vinci', age: 'I', kind: 'leader' },
  { id: 'michelangelo', name: 'Michelangelo', age: 'I', kind: 'leader' },
  { id: 'nostradamus', name: 'Nostradamus', age: 'I', kind: 'leader' },
  { id: 'saladin', name: 'Saladin', age: 'I', kind: 'leader' },

  // Age II leaders (12)
  { id: 'alfred_nobel', name: 'Alfred Nobel', age: 'II', kind: 'leader' },
  { id: 'antoni_gaudi', name: 'Antoni Gaudí', age: 'II', kind: 'leader' },
  { id: 'catherine_the_great', name: 'Catherine the Great', age: 'II', kind: 'leader' },
  { id: 'charles_darwin', name: 'Charles Darwin', age: 'II', kind: 'leader' },
  { id: 'isaac_newton', name: 'Isaac Newton', age: 'II', kind: 'leader' },
  { id: 'james_cook', name: 'James Cook', age: 'II', kind: 'leader' },
  { id: 'james_watt', name: 'James Watt', age: 'II', kind: 'leader' },
  { id: 'johann_sebastian_bach', name: 'Johann Sebastian Bach', age: 'II', kind: 'leader' },
  { id: 'maria_theresa', name: 'Maria Theresa', age: 'II', kind: 'leader' },
  { id: 'maximilien_robespierre', name: 'Maximilien Robespierre', age: 'II', kind: 'leader' },
  { id: 'napoleon_bonaparte', name: 'Napoleon Bonaparte', age: 'II', kind: 'leader' },
  { id: 'william_shakespeare', name: 'William Shakespeare', age: 'II', kind: 'leader' },

  // Age III leaders (12)
  { id: 'albert_einstein', name: 'Albert Einstein', age: 'III', kind: 'leader' },
  { id: 'bill_gates', name: 'Bill Gates', age: 'III', kind: 'leader' },
  { id: 'charlie_chaplin', name: 'Charlie Chaplin', age: 'III', kind: 'leader' },
  { id: 'ian_fleming', name: 'Ian Fleming', age: 'III', kind: 'leader' },
  { id: 'mahatma_gandhi', name: 'Mahatma Gandhi', age: 'III', kind: 'leader' },
  { id: 'marie_curie', name: 'Marie Curie', age: 'III', kind: 'leader' },
  { id: 'marlene_dietrich', name: 'Marlene Dietrich', age: 'III', kind: 'leader' },
  { id: 'nelson_mandela', name: 'Nelson Mandela', age: 'III', kind: 'leader' },
  { id: 'pierre_de_coubertin', name: 'Pierre de Coubertin', age: 'III', kind: 'leader' },
  { id: 'sid_meier', name: 'Sid Meier', age: 'III', kind: 'leader' },
  { id: 'steve_jobs', name: 'Steve Jobs', age: 'III', kind: 'leader' },
  { id: 'winston_churchill', name: 'Winston Churchill', age: 'III', kind: 'leader' },

  // Age A wonders (8)
  { id: 'acropolis', name: 'Acropolis', age: 'A', kind: 'wonder' },
  { id: 'colosseum', name: 'Colosseum', age: 'A', kind: 'wonder' },
  { id: 'colossus', name: 'Colossus', age: 'A', kind: 'wonder' },
  { id: 'hanging_gardens', name: 'Hanging Gardens', age: 'A', kind: 'wonder' },
  { id: 'library_of_alexandria', name: 'Library of Alexandria', age: 'A', kind: 'wonder' },
  { id: 'pyramids', name: 'Pyramids', age: 'A', kind: 'wonder' },
  { id: 'roman_roads', name: 'Roman Roads', age: 'A', kind: 'wonder' },
  { id: 'stonehenge', name: 'Stonehenge', age: 'A', kind: 'wonder' },

  // Age I wonders (8)
  { id: 'forbidden_city', name: 'Forbidden City', age: 'I', kind: 'wonder' },
  { id: 'great_wall', name: 'Great Wall', age: 'I', kind: 'wonder' },
  { id: 'himeji_castle', name: 'Himeji Castle', age: 'I', kind: 'wonder' },
  { id: 'machu_picchu', name: 'Machu Picchu', age: 'I', kind: 'wonder' },
  { id: 'silk_road', name: 'Silk Road', age: 'I', kind: 'wonder' },
  { id: 'st_peters_basilica', name: "St. Peter's Basilica", age: 'I', kind: 'wonder' },
  { id: 'taj_mahal', name: 'Taj Mahal', age: 'I', kind: 'wonder' },
  { id: 'universitas_carolina', name: 'Universitas Carolina', age: 'I', kind: 'wonder' },

  // Age II wonders (8)
  { id: 'eiffel_tower', name: 'Eiffel Tower', age: 'II', kind: 'wonder' },
  { id: 'harvard_college', name: 'Harvard College', age: 'II', kind: 'wonder' },
  { id: 'kremlin', name: 'Kremlin', age: 'II', kind: 'wonder' },
  { id: 'louvre', name: 'Louvre', age: 'II', kind: 'wonder' },
  { id: 'ocean_liner_service', name: 'Ocean Liner Service', age: 'II', kind: 'wonder' },
  { id: 'statue_of_liberty', name: 'Statue of Liberty', age: 'II', kind: 'wonder' },
  { id: 'suez_canal', name: 'Suez Canal', age: 'II', kind: 'wonder' },
  { id: 'transcontinental_railroad', name: 'Transcontinental Railroad', age: 'II', kind: 'wonder' },

  // Age III wonders (8)
  { id: 'empire_state_building', name: 'Empire State Building', age: 'III', kind: 'wonder' },
  { id: 'fast_food_chains', name: 'Fast Food Chains', age: 'III', kind: 'wonder' },
  { id: 'hollywood', name: 'Hollywood', age: 'III', kind: 'wonder' },
  { id: 'international_red_cross', name: 'International Red Cross', age: 'III', kind: 'wonder' },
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
