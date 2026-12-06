export interface Translations {
  // Sections
  settings: string;

  // Settings
  city: string;
  language: string;
  customCity: string;
  enterYourCity: string;
  selectCity: string;

  // Reading
  pagesPerPrayer: string;
  currentPage: string;
  progressText: string;
  quranCompleted: string;
  khatm: string;

  // Notifications
  receiveReminders: string;
  deletePageMessage: string;

  // Theme
  theme: string;
  themeAuto: string;
  themeLight: string;
  themeDark: string;

  // Prayer names
  fajr: string;
  dhuhr: string;
  asr: string;
  maghrib: string;
  isha: string;

  // Languages
  russian: string;
  english: string;
  uzbek: string;

  // Loading and errors
  loading: string;
  error: string;
  loadFailed: string;
  retry: string;

  // Streak
  streak: string;
  daysStreak: string;
  startStreak: string;

  // Hero card
  completionShort: string;

  // Streak states (see Paper artboard "4 · Серия — состояния")
  startStreakToday: string;
  startStreakHint: string;
  startOver: string;
  best: string;
  firstDayOfStreak: string;
  streakFrozen: string;
  streakAlive: string;

  // Streak repair (када). {pages} and {days} are substituted at render time.
  repairTitle: string;
  repairBody: string;
  repairCta: string;
  repairCooldown: string;
  repairCredited: string;
}

export const translations: Record<'ru' | 'en' | 'uz', Translations> = {
  ru: {
    // Sections
    settings: 'Настройки',


    // Settings
    city: 'Город',
    language: 'Язык',
    customCity: 'Другой город...',
    enterYourCity: 'Введите ваш город',
    selectCity: 'Выберите город',

    // Reading
    pagesPerPrayer: 'Страниц на молитву',
    currentPage: 'Текущая страница',
    progressText: 'из',
    quranCompleted: 'Коран прочитан полностью 🎉',
    khatm: 'Хатм',

    // Notifications
    receiveReminders: 'Получать напоминания',
    deletePageMessage: 'Удалять сообщение со страницей',

    // Theme
    theme: 'Тема',
    themeAuto: 'Авто',
    themeLight: 'Светлая',
    themeDark: 'Тёмная',

    // Prayer names
    fajr: 'Фаджр',
    dhuhr: 'Зухр',
    asr: 'Аср',
    maghrib: 'Магриб',
    isha: 'Иша',

    // Languages
    russian: 'Русский',
    english: 'English',
    uzbek: 'O\'zbek',

    // Loading and errors
    loading: 'Загрузка...',
    error: 'Ошибка',
    loadFailed: 'Не удалось загрузить настройки. Проверьте соединение.',
    retry: 'Повторить',

    // Streak
    streak: 'Серия',
    daysStreak: 'дней подряд',
    startStreak: 'Начните серию!',

    completionShort: 'закончите',

    startStreakToday: 'начни серию сегодня',
    startStreakHint: 'прочитай одну страницу после намаза',
    startOver: 'начни заново',
    best: 'лучшая:',
    firstDayOfStreak: 'первый день серии',
    streakFrozen: 'серия замерла',
    streakAlive: 'дней подряд, серия жива',

    repairTitle: 'Возмести вчерашний день',
    repairBody: 'Прочитай сегодня {pages} {pagesWord} вместо {norm}, и серия из {days} {daysWord} продолжится.',
    repairCta: 'Читать {pages} {pagesWord}',
    repairCooldown: 'доступно раз в 7 дней',
    repairCredited: 'Засчитано. Следующее возмещение через 7 дней.',
  },
  
  en: {
    // Sections
    settings: 'Settings',


    // Settings
    city: 'City',
    language: 'Language',
    customCity: 'Other city...',
    enterYourCity: 'Enter your city',
    selectCity: 'Select city',

    // Reading
    pagesPerPrayer: 'Pages per prayer',
    currentPage: 'Current page',
    progressText: 'of',
    quranCompleted: 'Quran completed 🎉',
    khatm: 'Khatm',

    // Notifications
    receiveReminders: 'Receive reminders',
    deletePageMessage: 'Delete page message',

    // Theme
    theme: 'Theme',
    themeAuto: 'Auto',
    themeLight: 'Light',
    themeDark: 'Dark',

    // Prayer names
    fajr: 'Fajr',
    dhuhr: 'Dhuhr',
    asr: 'Asr',
    maghrib: 'Maghrib',
    isha: 'Isha',

    // Languages
    russian: 'Русский',
    english: 'English',
    uzbek: 'O\'zbek',

    // Loading and errors
    loading: 'Loading...',
    error: 'Error',
    loadFailed: 'Failed to load settings. Check your connection.',
    retry: 'Retry',

    // Streak
    streak: 'Streak',
    daysStreak: 'days streak',
    startStreak: 'Start your streak!',

    completionShort: 'finishing',

    startStreakToday: 'start your streak today',
    startStreakHint: 'read one page after a prayer',
    startOver: 'start over',
    best: 'best:',
    firstDayOfStreak: 'first day of the streak',
    streakFrozen: 'streak on hold',
    streakAlive: 'days streak, still alive',

    repairTitle: 'Make up for yesterday',
    repairBody: 'Read {pages} {pagesWord} today instead of {norm}, and your {days}-day streak continues.',
    repairCta: 'Read {pages} {pagesWord}',
    repairCooldown: 'available once every 7 days',
    repairCredited: 'Counted. Next repair available in 7 days.',
  },

  uz: {
    // Sections
    settings: 'Sozlamalar',


    // Settings
    city: 'Shahar',
    language: 'Til',
    customCity: 'Boshqa shahar...',
    enterYourCity: 'Shahringizni kiriting',
    selectCity: 'Shaharni tanlang',

    // Reading
    pagesPerPrayer: 'Har bir namozga sahifa',
    currentPage: 'Joriy sahifa',
    progressText: 'dan',
    quranCompleted: 'Qur\'on to\'liq o\'qildi 🎉',
    khatm: 'Xatm',

    // Notifications
    receiveReminders: 'Eslatmalarni olish',
    deletePageMessage: 'Sahifa xabarini o\'chirish',

    // Theme
    theme: 'Mavzu',
    themeAuto: 'Avto',
    themeLight: 'Yorqin',
    themeDark: 'Tungi',

    // Prayer names
    fajr: 'Bomdod',
    dhuhr: 'Peshin',
    asr: 'Asr',
    maghrib: 'Shom',
    isha: 'Xufton',

    // Languages
    russian: 'Русский',
    english: 'English',
    uzbek: 'O\'zbek',

    // Loading and errors
    loading: 'Yuklanmoqda...',
    error: 'Xatolik',
    loadFailed: 'Sozlamalarni yuklab bo\'lmadi. Internetni tekshiring.',
    retry: 'Qayta urinish',

    // Streak
    streak: 'Ketma-ketlik',
    daysStreak: 'kun ketma-ket',
    startStreak: 'Boshlang!',

    completionShort: 'tugatasiz',

    startStreakToday: 'bugun ketma-ketlikni boshlang',
    startStreakHint: 'namozdan keyin bir sahifa o\'qing',
    startOver: 'qaytadan boshlang',
    best: 'eng yaxshi:',
    firstDayOfStreak: 'ketma-ketlikning birinchi kuni',
    streakFrozen: 'ketma-ketlik to\'xtadi',
    streakAlive: 'kun ketma-ket, davom etmoqda',

    repairTitle: 'Kechagi kunni qoplang',
    repairBody: 'Bugun {norm} o\'rniga {pages} {pagesWord} o\'qing va {days} {daysWord} ketma-ketlik davom etadi.',
    repairCta: '{pages} {pagesWord} o\'qish',
    repairCooldown: '7 kunda bir marta mavjud',
    repairCredited: 'Hisobga olindi. Keyingi qoplash 7 kundan so\'ng.',
  },
};

export function getTranslation(language: 'ru' | 'en' | 'uz', key: keyof Translations): string {
  return translations[language][key] || translations.ru[key];
}

/**
 * Russian picks one of three forms by the last digits; English by n === 1;
 * Uzbek has a single form. Used for the repair copy, where the page count is
 * the user's own daily norm and can be anything from 1 to 300.
 */
export function pagesWord(n: number, language: 'ru' | 'en' | 'uz'): string {
  if (language === 'uz') return 'sahifa';
  if (language === 'en') return n === 1 ? 'page' : 'pages';

  const lastTwo = n % 100;
  const lastOne = n % 10;
  if (lastTwo >= 11 && lastTwo <= 14) return 'страниц';
  if (lastOne === 1) return 'страницу';
  if (lastOne >= 2 && lastOne <= 4) return 'страницы';
  return 'страниц';
}

/** Same shape for "день / дня / дней" in "серия из N дней". */
export function daysWordGenitive(n: number, language: 'ru' | 'en' | 'uz'): string {
  if (language === 'uz') return 'kunlik';
  if (language === 'en') return n === 1 ? 'day' : 'days';

  const lastTwo = n % 100;
  const lastOne = n % 10;
  if (lastTwo >= 11 && lastTwo <= 14) return 'дней';
  if (lastOne === 1) return 'дня';
  if (lastOne >= 2 && lastOne <= 4) return 'дней';
  return 'дней';
}
