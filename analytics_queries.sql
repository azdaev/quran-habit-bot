-- ============================================
-- QURAN HABIT BOT - АНАЛИТИЧЕСКИЕ SQL ЗАПРОСЫ
-- ============================================

-- ============================================
-- 1. ОБЩАЯ СТАТИСТИКА ПОЛЬЗОВАТЕЛЕЙ
-- ============================================

-- Общая статистика по пользователям
SELECT
    COUNT(*) as total_users,
    COUNT(*) FILTER (WHERE is_active = true) as active_users,
    COUNT(*) FILTER (WHERE is_active = false) as inactive_users,
    ROUND(COUNT(*) FILTER (WHERE is_active = true)::numeric / COUNT(*) * 100, 2) as active_percentage
FROM users;

-- Распределение пользователей по языкам
SELECT
    language,
    COUNT(*) as users_count,
    ROUND(COUNT(*)::numeric / (SELECT COUNT(*) FROM users) * 100, 2) as percentage
FROM users
GROUP BY language
ORDER BY users_count DESC;

-- Топ 10 городов по количеству пользователей
SELECT
    city,
    COUNT(*) as users_count
FROM users
GROUP BY city
ORDER BY users_count DESC
LIMIT 10;

-- Распределение по настройкам "страниц за молитву"
SELECT
    pages_per_prayer,
    COUNT(*) as users_count,
    ROUND(COUNT(*)::numeric / (SELECT COUNT(*) FROM users) * 100, 2) as percentage
FROM users
GROUP BY pages_per_prayer
ORDER BY pages_per_prayer;


-- ============================================
-- 2. АНАЛИТИКА ПРОГРЕССА ЧТЕНИЯ
-- ============================================

-- Распределение пользователей по текущей странице (группы по 100 страниц)
SELECT
    CASE
        WHEN last_page BETWEEN 1 AND 100 THEN '1-100'
        WHEN last_page BETWEEN 101 AND 200 THEN '101-200'
        WHEN last_page BETWEEN 201 AND 300 THEN '201-300'
        WHEN last_page BETWEEN 301 AND 400 THEN '301-400'
        WHEN last_page BETWEEN 401 AND 500 THEN '401-500'
        WHEN last_page BETWEEN 501 AND 604 THEN '501-604'
    END as page_range,
    COUNT(*) as users_count,
    ROUND(AVG(last_page), 0) as avg_page_in_range
FROM users
GROUP BY page_range
ORDER BY MIN(last_page);

-- Пользователи, завершившие Коран (или близкие к завершению)
SELECT
    id,
    city,
    language,
    last_page,
    ROUND((last_page::numeric / 604) * 100, 2) as completion_percentage,
    created_at,
    EXTRACT(DAY FROM NOW() - created_at) as days_since_start
FROM users
WHERE last_page >= 550
ORDER BY last_page DESC;

-- Средний прогресс по дням использования
SELECT
    CASE
        WHEN days_active < 7 THEN '< 1 week'
        WHEN days_active < 30 THEN '1-4 weeks'
        WHEN days_active < 90 THEN '1-3 months'
        WHEN days_active < 180 THEN '3-6 months'
        ELSE '6+ months'
    END as usage_period,
    COUNT(*) as users_count,
    ROUND(AVG(last_page), 1) as avg_page,
    ROUND(AVG(last_page / NULLIF(days_active, 0)), 2) as avg_pages_per_day
FROM (
    SELECT
        id,
        last_page,
        EXTRACT(DAY FROM NOW() - created_at)::int as days_active
    FROM users
) as user_days
GROUP BY usage_period
ORDER BY MIN(days_active);


-- ============================================
-- 3. АНАЛИТИКА АКТИВНОСТИ ЧТЕНИЯ
-- ============================================

-- Общая статистика подтверждений чтения
SELECT
    COUNT(*) as total_confirmations,
    COUNT(DISTINCT user_id) as users_with_reads,
    SUM(pages_read) as total_pages_read,
    ROUND(AVG(pages_read), 2) as avg_pages_per_confirmation,
    ROUND(AVG(pages_read::numeric / NULLIF(pages_received, 0) * 100), 2) as avg_completion_rate
FROM user_confirmed_read;

-- Топ 10 самых активных читателей (за всё время)
SELECT
    u.id,
    u.city,
    u.language,
    u.last_page,
    COUNT(ucr.id) as total_confirmations,
    SUM(ucr.pages_read) as total_pages_read,
    ROUND(AVG(ucr.pages_read), 2) as avg_pages_per_read
FROM users u
LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
GROUP BY u.id, u.city, u.language, u.last_page
ORDER BY total_pages_read DESC NULLS LAST
LIMIT 10;

-- Активность чтения по дням недели
SELECT
    TO_CHAR(read_at, 'Day') as day_of_week,
    EXTRACT(DOW FROM read_at) as day_number,
    COUNT(*) as confirmations_count,
    SUM(pages_read) as total_pages,
    ROUND(AVG(pages_read), 2) as avg_pages
FROM user_confirmed_read
GROUP BY day_of_week, day_number
ORDER BY day_number;

-- Активность чтения по часам дня
SELECT
    EXTRACT(HOUR FROM read_at) as hour,
    COUNT(*) as confirmations_count,
    SUM(pages_read) as total_pages,
    ROUND(AVG(pages_read), 2) as avg_pages
FROM user_confirmed_read
GROUP BY hour
ORDER BY hour;

-- Streak (серия дней подряд) - топ пользователи по непрерывности
WITH daily_reads AS (
    SELECT
        user_id,
        DATE(read_at) as read_date
    FROM user_confirmed_read
    GROUP BY user_id, DATE(read_at)
),
streak_groups AS (
    SELECT
        user_id,
        read_date,
        read_date - (ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY read_date))::int AS streak_group
    FROM daily_reads
),
streaks AS (
    SELECT
        user_id,
        MIN(read_date) as streak_start,
        MAX(read_date) as streak_end,
        COUNT(*) as streak_length
    FROM streak_groups
    GROUP BY user_id, streak_group
)
SELECT
    u.id,
    u.city,
    u.language,
    s.streak_length as max_streak_days,
    s.streak_start,
    s.streak_end,
    CASE
        WHEN s.streak_end = CURRENT_DATE THEN 'Active'
        WHEN s.streak_end = CURRENT_DATE - 1 THEN 'Active (Yesterday)'
        ELSE 'Ended'
    END as streak_status
FROM users u
JOIN (
    SELECT
        user_id,
        MAX(streak_length) as max_length
    FROM streaks
    GROUP BY user_id
) max_streaks ON u.id = max_streaks.user_id
JOIN streaks s ON u.id = s.user_id AND s.streak_length = max_streaks.max_length
ORDER BY s.streak_length DESC
LIMIT 20;


-- ============================================
-- 4. АНАЛИТИКА МОЛИТВ И УВЕДОМЛЕНИЙ
-- ============================================

-- Общая статистика prayer tasks
SELECT
    status,
    COUNT(*) as tasks_count,
    ROUND(COUNT(*)::numeric / (SELECT COUNT(*) FROM prayer_tasks) * 100, 2) as percentage
FROM prayer_tasks
GROUP BY status
ORDER BY tasks_count DESC;

-- Статистика по молитвам
SELECT
    prayer_name,
    COUNT(*) as total_tasks,
    COUNT(*) FILTER (WHERE status = 'completed') as completed,
    COUNT(*) FILTER (WHERE status = 'failed') as failed,
    COUNT(*) FILTER (WHERE status = 'pending') as pending,
    ROUND(COUNT(*) FILTER (WHERE status = 'completed')::numeric / COUNT(*) * 100, 2) as success_rate
FROM prayer_tasks
GROUP BY prayer_name
ORDER BY
    CASE prayer_name
        WHEN 'fajr' THEN 1
        WHEN 'dhuhr' THEN 2
        WHEN 'asr' THEN 3
        WHEN 'maghrib' THEN 4
        WHEN 'isha' THEN 5
    END;

-- Пользователи с наибольшим количеством ошибок отправки
SELECT
    u.id,
    u.city,
    u.is_active,
    COUNT(*) FILTER (WHERE pt.status = 'failed') as failed_tasks,
    COUNT(*) FILTER (WHERE pt.status = 'completed') as completed_tasks,
    ROUND(
        COUNT(*) FILTER (WHERE pt.status = 'failed')::numeric /
        NULLIF(COUNT(*), 0) * 100,
        2
    ) as failure_rate
FROM users u
LEFT JOIN prayer_tasks pt ON u.id = pt.user_id
GROUP BY u.id, u.city, u.is_active
HAVING COUNT(*) FILTER (WHERE pt.status = 'failed') > 0
ORDER BY failed_tasks DESC
LIMIT 20;

-- Распределение пользователей по enabled_prayers_mask
SELECT
    enabled_prayers_mask,
    COUNT(*) as users_count,
    CASE
        WHEN enabled_prayers_mask = 31 THEN 'All prayers (31)'
        WHEN enabled_prayers_mask = 0 THEN 'No prayers (0)'
        ELSE 'Custom (' || enabled_prayers_mask || ')'
    END as prayers_config
FROM users
GROUP BY enabled_prayers_mask
ORDER BY users_count DESC;

-- Декодирование enabled_prayers_mask - какие молитвы включены
SELECT
    COUNT(*) FILTER (WHERE enabled_prayers_mask & 1 > 0) as fajr_enabled,
    COUNT(*) FILTER (WHERE enabled_prayers_mask & 2 > 0) as dhuhr_enabled,
    COUNT(*) FILTER (WHERE enabled_prayers_mask & 4 > 0) as asr_enabled,
    COUNT(*) FILTER (WHERE enabled_prayers_mask & 8 > 0) as maghrib_enabled,
    COUNT(*) FILTER (WHERE enabled_prayers_mask & 16 > 0) as isha_enabled,
    COUNT(*) as total_active_users
FROM users
WHERE is_active = true;


-- ============================================
-- 5. RETENTION И ENGAGEMENT АНАЛИТИКА
-- ============================================

-- Cohort Analysis - пользователи по месяцам регистрации
SELECT
    DATE_TRUNC('month', created_at) as cohort_month,
    COUNT(*) as users_registered,
    COUNT(*) FILTER (WHERE is_active = true) as still_active,
    ROUND(
        COUNT(*) FILTER (WHERE is_active = true)::numeric / COUNT(*) * 100,
        2
    ) as retention_rate
FROM users
GROUP BY cohort_month
ORDER BY cohort_month DESC;

-- Churn analysis - неактивные пользователи
WITH last_activity AS (
    SELECT
        u.id,
        u.is_active,
        u.created_at,
        MAX(ucr.read_at) as last_read_date,
        EXTRACT(DAY FROM NOW() - MAX(ucr.read_at))::int as days_since_last_read
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.id, u.is_active, u.created_at
)
SELECT
    CASE
        WHEN days_since_last_read IS NULL THEN 'Never read'
        WHEN days_since_last_read < 7 THEN '< 1 week'
        WHEN days_since_last_read < 30 THEN '1-4 weeks'
        WHEN days_since_last_read < 90 THEN '1-3 months'
        ELSE '3+ months'
    END as inactivity_period,
    COUNT(*) as users_count,
    COUNT(*) FILTER (WHERE is_active = false) as deactivated
FROM last_activity
GROUP BY inactivity_period
ORDER BY MIN(COALESCE(days_since_last_read, 999999));

-- Engagement score - комплексная метрика активности
WITH user_engagement AS (
    SELECT
        u.id,
        u.city,
        u.language,
        u.is_active,
        u.last_page,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_registered,
        COUNT(ucr.id) as total_reads,
        COALESCE(SUM(ucr.pages_read), 0) as total_pages_read,
        MAX(ucr.read_at) as last_read_date
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.id, u.city, u.language, u.is_active, u.last_page, u.created_at
)
SELECT
    id,
    city,
    language,
    is_active,
    last_page,
    total_reads,
    total_pages_read,
    days_registered,
    ROUND(total_reads::numeric / NULLIF(days_registered, 0), 2) as reads_per_day,
    ROUND(total_pages_read::numeric / NULLIF(days_registered, 0), 2) as pages_per_day,
    -- Engagement score (0-100)
    LEAST(100, ROUND(
        (total_reads::numeric / NULLIF(days_registered, 0) * 10) +
        (last_page::numeric / 604 * 50) +
        CASE
            WHEN last_read_date >= CURRENT_DATE - 7 THEN 20
            WHEN last_read_date >= CURRENT_DATE - 30 THEN 10
            ELSE 0
        END
    )) as engagement_score
FROM user_engagement
WHERE days_registered > 0
ORDER BY engagement_score DESC
LIMIT 50;


-- ============================================
-- 6. CONVERSION И GOAL COMPLETION
-- ============================================

-- Воронка конверсии: регистрация -> первое чтение -> 10+ чтений
WITH funnel AS (
    SELECT
        'Step 1: Registered' as step,
        1 as step_order,
        COUNT(*) as users_count
    FROM users

    UNION ALL

    SELECT
        'Step 2: First read',
        2,
        COUNT(DISTINCT user_id)
    FROM user_confirmed_read

    UNION ALL

    SELECT
        'Step 3: 10+ reads',
        3,
        COUNT(DISTINCT user_id)
    FROM user_confirmed_read
    GROUP BY user_id
    HAVING COUNT(*) >= 10

    UNION ALL

    SELECT
        'Step 4: 50+ reads',
        4,
        COUNT(DISTINCT user_id)
    FROM user_confirmed_read
    GROUP BY user_id
    HAVING COUNT(*) >= 50

    UNION ALL

    SELECT
        'Step 5: Completed (604 pages)',
        5,
        COUNT(*)
    FROM users
    WHERE last_page >= 604
)
SELECT
    step,
    users_count,
    LAG(users_count) OVER (ORDER BY step_order) as previous_step_count,
    ROUND(
        users_count::numeric /
        LAG(users_count) OVER (ORDER BY step_order) * 100,
        2
    ) as conversion_rate
FROM funnel
ORDER BY step_order;

-- Время до первого чтения
SELECT
    PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY time_to_first_read) as median_hours,
    PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY time_to_first_read) as p25_hours,
    PERCENTILE_CONT(0.75) WITHIN GROUP (ORDER BY time_to_first_read) as p75_hours,
    AVG(time_to_first_read) as avg_hours
FROM (
    SELECT
        u.id,
        EXTRACT(EPOCH FROM (MIN(ucr.read_at) - u.created_at)) / 3600 as time_to_first_read
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    WHERE ucr.read_at IS NOT NULL
    GROUP BY u.id, u.created_at
) as first_reads;


-- ============================================
-- 7. ВРЕМЕННЫЕ ТРЕНДЫ
-- ============================================

-- Рост пользовательской базы по неделям
SELECT
    DATE_TRUNC('week', created_at) as week,
    COUNT(*) as new_users,
    SUM(COUNT(*)) OVER (ORDER BY DATE_TRUNC('week', created_at)) as cumulative_users
FROM users
GROUP BY week
ORDER BY week DESC
LIMIT 12;

-- Активность чтения по дням (последние 30 дней)
SELECT
    DATE(read_at) as read_date,
    COUNT(DISTINCT user_id) as active_users,
    COUNT(*) as total_confirmations,
    SUM(pages_read) as total_pages,
    ROUND(AVG(pages_read), 2) as avg_pages_per_confirmation
FROM user_confirmed_read
WHERE read_at >= CURRENT_DATE - 30
GROUP BY read_date
ORDER BY read_date DESC;

-- Сравнение активности: последняя неделя vs предыдущая
WITH this_week AS (
    SELECT
        COUNT(DISTINCT user_id) as active_users,
        COUNT(*) as confirmations,
        SUM(pages_read) as pages
    FROM user_confirmed_read
    WHERE read_at >= DATE_TRUNC('week', CURRENT_DATE)
),
last_week AS (
    SELECT
        COUNT(DISTINCT user_id) as active_users,
        COUNT(*) as confirmations,
        SUM(pages_read) as pages
    FROM user_confirmed_read
    WHERE read_at >= DATE_TRUNC('week', CURRENT_DATE) - INTERVAL '7 days'
        AND read_at < DATE_TRUNC('week', CURRENT_DATE)
)
SELECT
    'This week' as period,
    tw.active_users,
    tw.confirmations,
    tw.pages,
    ROUND((tw.active_users - lw.active_users)::numeric / NULLIF(lw.active_users, 0) * 100, 2) as users_change_pct,
    ROUND((tw.pages - lw.pages)::numeric / NULLIF(lw.pages, 0) * 100, 2) as pages_change_pct
FROM this_week tw, last_week lw

UNION ALL

SELECT
    'Last week',
    lw.active_users,
    lw.confirmations,
    lw.pages,
    NULL,
    NULL
FROM last_week lw;


-- ============================================
-- 8. ПРОБЛЕМНЫЕ ЗОНЫ И АНОМАЛИИ
-- ============================================

-- Пользователи с подозрительно низким прогрессом
SELECT
    u.id,
    u.city,
    u.last_page,
    EXTRACT(DAY FROM NOW() - u.created_at)::int as days_registered,
    COUNT(ucr.id) as total_reads,
    ROUND(u.last_page::numeric / NULLIF(EXTRACT(DAY FROM NOW() - u.created_at)::int, 0), 2) as pages_per_day
FROM users u
LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
WHERE EXTRACT(DAY FROM NOW() - u.created_at) > 30
GROUP BY u.id, u.city, u.last_page, u.created_at
HAVING COUNT(ucr.id) < 5 OR u.last_page < 10
ORDER BY days_registered DESC
LIMIT 20;

-- Пользователи с несоответствием: много подтверждений, но низкий last_page
SELECT
    u.id,
    u.city,
    u.last_page,
    COUNT(ucr.id) as total_confirmations,
    SUM(ucr.pages_read) as total_pages_read,
    u.last_page - SUM(ucr.pages_read) as page_discrepancy
FROM users u
JOIN user_confirmed_read ucr ON u.id = ucr.user_id
GROUP BY u.id, u.city, u.last_page
HAVING ABS(u.last_page - SUM(ucr.pages_read)) > 50
ORDER BY ABS(u.last_page - SUM(ucr.pages_read)) DESC
LIMIT 20;

-- Анализ partial reading (недочитанные страницы)
SELECT
    COUNT(*) as total_sessions,
    COUNT(*) FILTER (WHERE pages_read = pages_received) as fully_completed,
    COUNT(*) FILTER (WHERE pages_read < pages_received) as partially_completed,
    ROUND(AVG(pages_read::numeric / NULLIF(pages_received, 0) * 100), 2) as avg_completion_rate,
    SUM(pages_received - pages_read) as total_skipped_pages
FROM user_confirmed_read
WHERE pages_received > 0;


-- ============================================
-- 9. БЛОКИРОВКИ И NEW VS BLOCKED
-- ============================================

-- Ежедневная статистика: новые пользователи, заблокировавшие, дельта и процент блокировок
-- Пример: за день пришло 90, из них 40 заблокировали -> delta = 50, blocked_pct = 44.44
SELECT
    d.day,
    d.new_users,
    COALESCE(b.blocked_users, 0) AS blocked_users,
    d.new_users - COALESCE(b.blocked_users, 0) AS delta,
    ROUND(
        COALESCE(b.blocked_users, 0)::numeric
        / NULLIF(d.new_users, 0) * 100,
        2
    ) AS blocked_pct
FROM (
    SELECT
        DATE(created_at) AS day,
        COUNT(*) AS new_users
    FROM users
    GROUP BY DATE(created_at)
) d
LEFT JOIN (
    SELECT
        DATE(blocked_at) AS day,
        COUNT(*) AS blocked_users
    FROM users
    WHERE blocked_at IS NOT NULL
    GROUP BY DATE(blocked_at)
) b ON d.day = b.day
ORDER BY d.day DESC;

