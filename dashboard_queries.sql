-- ============================================
-- QURAN HABIT BOT - DASHBOARD & MONITORING QUERIES
-- Запросы для отображения на дашбордах и мониторинга в реальном времени
-- ============================================

-- ============================================
-- EXECUTIVE DASHBOARD - Ключевые метрики
-- ============================================

-- KPI Overview (основные показатели)
WITH daily_stats AS (
    SELECT
        COUNT(DISTINCT user_id) as dau,
        COUNT(*) as daily_confirmations,
        SUM(pages_read) as daily_pages
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE
),
weekly_stats AS (
    SELECT
        COUNT(DISTINCT user_id) as wau
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE - INTERVAL '7 days'
),
monthly_stats AS (
    SELECT
        COUNT(DISTINCT user_id) as mau
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE - INTERVAL '30 days'
)
SELECT
    -- User metrics
    (SELECT COUNT(*) FROM users) as total_users,
    (SELECT COUNT(*) FROM users WHERE is_active = true) as active_users,
    ds.dau as daily_active_users,
    ws.wau as weekly_active_users,
    ms.mau as monthly_active_users,

    -- Engagement metrics
    ds.daily_confirmations,
    ds.daily_pages,
    ROUND(ds.daily_pages::numeric / NULLIF(ds.dau, 0), 2) as avg_pages_per_dau,

    -- Progress metrics
    (SELECT ROUND(AVG(last_page), 0) FROM users) as avg_current_page,
    (SELECT COUNT(*) FROM users WHERE last_page >= 604) as users_completed_quran,

    -- Task metrics
    (SELECT COUNT(*) FROM prayer_tasks WHERE status = 'pending') as pending_tasks,
    (SELECT COUNT(*) FROM prayer_tasks WHERE created_at >= CURRENT_DATE AND status = 'failed') as failed_tasks_today
FROM daily_stats ds, weekly_stats ws, monthly_stats ms;


-- ============================================
-- REAL-TIME MONITORING
-- ============================================

-- Активность за последние 24 часа (по часам)
SELECT
    DATE_TRUNC('hour', read_at) as hour,
    COUNT(DISTINCT user_id) as unique_users,
    COUNT(*) as confirmations,
    SUM(pages_read) as pages_read
FROM user_confirmed_read
WHERE read_at >= NOW() - INTERVAL '24 hours'
GROUP BY hour
ORDER BY hour DESC;

-- Последние 20 активностей в реальном времени
SELECT
    u.id as user_id,
    u.city,
    ucr.pages_read,
    ucr.pages_received,
    ucr.read_at,
    EXTRACT(EPOCH FROM NOW() - ucr.read_at)::int / 60 as minutes_ago
FROM user_confirmed_read ucr
JOIN users u ON ucr.user_id = u.id
ORDER BY ucr.read_at DESC
LIMIT 20;

-- Статус prayer tasks на сегодня
SELECT
    prayer_name,
    status,
    COUNT(*) as count,
    ROUND(AVG(attempts), 2) as avg_attempts
FROM prayer_tasks
WHERE DATE(scheduled_time) = CURRENT_DATE
GROUP BY prayer_name, status
ORDER BY
    CASE prayer_name
        WHEN 'fajr' THEN 1
        WHEN 'dhuhr' THEN 2
        WHEN 'asr' THEN 3
        WHEN 'maghrib' THEN 4
        WHEN 'isha' THEN 5
    END,
    status;

-- Health check - проблемы которые требуют внимания
SELECT
    'High failed tasks rate' as issue,
    COUNT(*) as count,
    'WARNING' as severity
FROM prayer_tasks
WHERE created_at >= CURRENT_DATE - 1
    AND status = 'failed'
HAVING COUNT(*) > 100

UNION ALL

SELECT
    'Users with enabled notifications but no tasks',
    COUNT(*),
    'ERROR'
FROM users u
WHERE u.is_active = true
    AND NOT EXISTS (
        SELECT 1 FROM prayer_tasks pt
        WHERE pt.user_id = u.id
            AND pt.scheduled_time >= CURRENT_DATE
    )
HAVING COUNT(*) > 0

UNION ALL

SELECT
    'Zero activity today',
    0,
    'CRITICAL'
WHERE NOT EXISTS (
    SELECT 1 FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE
);


-- ============================================
-- GROWTH DASHBOARD
-- ============================================

-- Ежедневный рост пользователей (последние 30 дней)
SELECT
    DATE(created_at) as registration_date,
    COUNT(*) as new_users,
    SUM(COUNT(*)) OVER (ORDER BY DATE(created_at)) as cumulative_users
FROM users
WHERE created_at >= CURRENT_DATE - 30
GROUP BY DATE(created_at)
ORDER BY registration_date DESC;

-- DAU/MAU Ratio (stickiness metric)
WITH dau AS (
    SELECT COUNT(DISTINCT user_id) as count
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE
),
mau AS (
    SELECT COUNT(DISTINCT user_id) as count
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE - INTERVAL '30 days'
)
SELECT
    dau.count as dau,
    mau.count as mau,
    ROUND(dau.count::numeric / NULLIF(mau.count, 0) * 100, 2) as stickiness_ratio
FROM dau, mau;

-- Retention cohort (упрощенная версия для дашборда)
SELECT
    DATE_TRUNC('month', created_at) as cohort,
    COUNT(*) as users_registered,
    COUNT(*) FILTER (
        WHERE EXISTS (
            SELECT 1 FROM user_confirmed_read ucr
            WHERE ucr.user_id = users.id
                AND ucr.read_at >= CURRENT_DATE - 7
        )
    ) as active_last_7_days,
    ROUND(
        COUNT(*) FILTER (
            WHERE EXISTS (
                SELECT 1 FROM user_confirmed_read ucr
                WHERE ucr.user_id = users.id
                    AND ucr.read_at >= CURRENT_DATE - 7
            )
        )::numeric / COUNT(*) * 100,
        2
    ) as retention_rate
FROM users
WHERE created_at >= CURRENT_DATE - INTERVAL '6 months'
GROUP BY cohort
ORDER BY cohort DESC;


-- ============================================
-- USER ENGAGEMENT DASHBOARD
-- ============================================

-- Распределение пользователей по уровням активности
WITH user_activity AS (
    SELECT
        u.id,
        COUNT(ucr.id) as read_count,
        MAX(ucr.read_at) as last_read
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
        AND ucr.read_at >= CURRENT_DATE - 30
    GROUP BY u.id
)
SELECT
    CASE
        WHEN read_count >= 50 THEN 'Super Active (50+)'
        WHEN read_count >= 20 THEN 'Very Active (20-49)'
        WHEN read_count >= 10 THEN 'Active (10-19)'
        WHEN read_count >= 1 THEN 'Low Active (1-9)'
        ELSE 'Inactive (0)'
    END as activity_level,
    COUNT(*) as users_count,
    ROUND(AVG(read_count), 2) as avg_reads
FROM user_activity
GROUP BY activity_level
ORDER BY MIN(read_count) DESC;

-- Reading completion funnel
SELECT
    '100% Complete (604 pages)' as milestone,
    1 as order_num,
    COUNT(*) as users_count
FROM users WHERE last_page >= 604

UNION ALL SELECT '90%+ Complete (543+ pages)', 2, COUNT(*) FROM users WHERE last_page >= 543
UNION ALL SELECT '75%+ Complete (453+ pages)', 3, COUNT(*) FROM users WHERE last_page >= 453
UNION ALL SELECT '50%+ Complete (302+ pages)', 4, COUNT(*) FROM users WHERE last_page >= 302
UNION ALL SELECT '25%+ Complete (151+ pages)', 5, COUNT(*) FROM users WHERE last_page >= 151
UNION ALL SELECT 'Started (1+ pages)', 6, COUNT(*) FROM users WHERE last_page >= 1

ORDER BY order_num;

-- Best performing cities (top 15)
SELECT
    u.city,
    COUNT(DISTINCT u.id) as users_count,
    ROUND(AVG(u.last_page), 0) as avg_page,
    COUNT(ucr.id) as total_confirmations,
    ROUND(AVG(ucr.pages_read), 2) as avg_pages_per_confirmation
FROM users u
LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
GROUP BY u.city
HAVING COUNT(DISTINCT u.id) >= 3
ORDER BY total_confirmations DESC
LIMIT 15;


-- ============================================
-- PRAYER NOTIFICATIONS DASHBOARD
-- ============================================

-- Success rate по молитвам (за последние 7 дней)
SELECT
    prayer_name,
    COUNT(*) as total_tasks,
    COUNT(*) FILTER (WHERE status = 'completed') as completed,
    COUNT(*) FILTER (WHERE status = 'failed') as failed,
    COUNT(*) FILTER (WHERE status = 'pending') as pending,
    ROUND(
        COUNT(*) FILTER (WHERE status = 'completed')::numeric /
        NULLIF(COUNT(*), 0) * 100,
        2
    ) as success_rate,
    ROUND(AVG(attempts), 2) as avg_attempts
FROM prayer_tasks
WHERE created_at >= CURRENT_DATE - 7
GROUP BY prayer_name
ORDER BY
    CASE prayer_name
        WHEN 'fajr' THEN 1
        WHEN 'dhuhr' THEN 2
        WHEN 'asr' THEN 3
        WHEN 'maghrib' THEN 4
        WHEN 'isha' THEN 5
    END;

-- Most common error messages
SELECT
    error_message,
    COUNT(*) as error_count,
    COUNT(DISTINCT user_id) as affected_users,
    MAX(created_at) as last_occurrence
FROM prayer_tasks
WHERE status = 'failed'
    AND error_message IS NOT NULL
    AND created_at >= CURRENT_DATE - 7
GROUP BY error_message
ORDER BY error_count DESC
LIMIT 10;

-- Users with custom prayer configurations
SELECT
    enabled_prayers_mask,
    COUNT(*) as users_count,
    CONCAT(
        CASE WHEN enabled_prayers_mask & 1 > 0 THEN 'Fajr ' ELSE '' END,
        CASE WHEN enabled_prayers_mask & 2 > 0 THEN 'Dhuhr ' ELSE '' END,
        CASE WHEN enabled_prayers_mask & 4 > 0 THEN 'Asr ' ELSE '' END,
        CASE WHEN enabled_prayers_mask & 8 > 0 THEN 'Maghrib ' ELSE '' END,
        CASE WHEN enabled_prayers_mask & 16 > 0 THEN 'Isha ' ELSE '' END
    ) as enabled_prayers
FROM users
WHERE is_active = true
GROUP BY enabled_prayers_mask
ORDER BY users_count DESC;


-- ============================================
-- READING PATTERNS DASHBOARD
-- ============================================

-- Heatmap: день недели × час дня
SELECT
    EXTRACT(DOW FROM read_at) as day_of_week,
    EXTRACT(HOUR FROM read_at) as hour_of_day,
    COUNT(*) as confirmations_count,
    COUNT(DISTINCT user_id) as unique_users
FROM user_confirmed_read
WHERE read_at >= CURRENT_DATE - 30
GROUP BY day_of_week, hour_of_day
ORDER BY day_of_week, hour_of_day;

-- Reading velocity (pages per day) distribution
WITH user_velocity AS (
    SELECT
        u.id,
        u.last_page,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_active,
        ROUND(u.last_page::numeric / NULLIF(EXTRACT(DAY FROM NOW() - u.created_at)::int, 0), 2) as pages_per_day
    FROM users u
    WHERE EXTRACT(DAY FROM NOW() - u.created_at) > 0
)
SELECT
    CASE
        WHEN pages_per_day >= 10 THEN '10+ pages/day (Fast)'
        WHEN pages_per_day >= 5 THEN '5-10 pages/day (Above avg)'
        WHEN pages_per_day >= 2 THEN '2-5 pages/day (Average)'
        WHEN pages_per_day >= 1 THEN '1-2 pages/day (Slow)'
        ELSE '< 1 page/day (Very slow)'
    END as velocity_category,
    COUNT(*) as users_count,
    ROUND(AVG(pages_per_day), 2) as avg_velocity,
    ROUND(AVG(last_page), 0) as avg_current_page
FROM user_velocity
GROUP BY velocity_category
ORDER BY MIN(pages_per_day) DESC;

-- Completion rate analysis (pages_read vs pages_received)
SELECT
    ROUND((pages_read::numeric / NULLIF(pages_received, 0) * 100) / 10) * 10 as completion_bucket,
    COUNT(*) as sessions_count,
    ROUND(AVG(pages_received), 2) as avg_pages_assigned,
    ROUND(AVG(pages_read), 2) as avg_pages_completed
FROM user_confirmed_read
WHERE pages_received > 0
GROUP BY completion_bucket
ORDER BY completion_bucket DESC;


-- ============================================
-- LEADERBOARDS
-- ============================================

-- Top readers this week
SELECT
    u.id,
    u.city,
    u.language,
    COUNT(ucr.id) as confirmations_this_week,
    SUM(ucr.pages_read) as pages_this_week,
    u.last_page as current_page
FROM users u
JOIN user_confirmed_read ucr ON u.id = ucr.user_id
WHERE ucr.read_at >= DATE_TRUNC('week', CURRENT_DATE)
GROUP BY u.id, u.city, u.language, u.last_page
ORDER BY pages_this_week DESC
LIMIT 10;

-- Top readers this month
SELECT
    u.id,
    u.city,
    u.language,
    COUNT(ucr.id) as confirmations_this_month,
    SUM(ucr.pages_read) as pages_this_month,
    u.last_page as current_page
FROM users u
JOIN user_confirmed_read ucr ON u.id = ucr.user_id
WHERE ucr.read_at >= DATE_TRUNC('month', CURRENT_DATE)
GROUP BY u.id, u.city, u.language, u.last_page
ORDER BY pages_this_month DESC
LIMIT 10;

-- Fastest completion (users who reached 604 pages)
SELECT
    u.id,
    u.city,
    u.created_at,
    u.last_page,
    EXTRACT(DAY FROM NOW() - u.created_at)::int as days_to_complete,
    ROUND(604::numeric / NULLIF(EXTRACT(DAY FROM NOW() - u.created_at)::int, 0), 2) as avg_pages_per_day
FROM users u
WHERE u.last_page >= 604
    AND EXTRACT(DAY FROM NOW() - u.created_at) > 0
ORDER BY days_to_complete ASC
LIMIT 10;

-- Current streak leaders
WITH daily_reads AS (
    SELECT
        user_id,
        DATE(read_at) as read_date
    FROM user_confirmed_read
    GROUP BY user_id, DATE(read_at)
),
current_streaks AS (
    SELECT
        user_id,
        COUNT(*) as streak_days
    FROM (
        SELECT
            user_id,
            read_date,
            read_date - (ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY read_date))::int as streak_group
        FROM daily_reads
    ) grouped
    WHERE streak_group = (
        SELECT MAX(d2.read_date - (ROW_NUMBER() OVER (ORDER BY d2.read_date))::int)
        FROM daily_reads d2
        WHERE d2.user_id = grouped.user_id
    )
    AND read_date >= CURRENT_DATE - streak_days
    GROUP BY user_id
)
SELECT
    u.id,
    u.city,
    u.language,
    cs.streak_days as current_streak,
    u.last_page
FROM users u
JOIN current_streaks cs ON u.id = cs.user_id
WHERE cs.streak_days >= 3
ORDER BY cs.streak_days DESC
LIMIT 20;


-- ============================================
-- ADMIN ALERTS & NOTIFICATIONS
-- ============================================

-- Users who might need help (registered but no activity for 7 days)
SELECT
    u.id,
    u.city,
    u.language,
    u.created_at,
    EXTRACT(DAY FROM NOW() - u.created_at)::int as days_registered,
    u.is_active,
    COALESCE(last_read.last_read_at, 'Never') as last_activity
FROM users u
LEFT JOIN (
    SELECT
        user_id,
        MAX(read_at)::text as last_read_at
    FROM user_confirmed_read
    GROUP BY user_id
) last_read ON u.id = last_read.user_id
WHERE EXTRACT(DAY FROM NOW() - u.created_at) >= 7
    AND (
        last_read.last_read_at IS NULL
        OR last_read.last_read_at::timestamp < NOW() - INTERVAL '7 days'
    )
ORDER BY u.created_at DESC
LIMIT 20;

-- Anomaly detection: unusual activity patterns
SELECT
    u.id,
    u.city,
    COUNT(ucr.id) as confirmations_today,
    SUM(ucr.pages_read) as pages_today,
    'Suspicious high activity' as alert_reason
FROM users u
JOIN user_confirmed_read ucr ON u.id = ucr.user_id
WHERE ucr.read_at >= CURRENT_DATE
GROUP BY u.id, u.city
HAVING COUNT(ucr.id) > 50  -- More than 50 confirmations in one day
ORDER BY confirmations_today DESC;

-- System health summary
SELECT
    'Total active tasks' as metric,
    COUNT(*)::text as value
FROM prayer_tasks
WHERE status = 'pending'

UNION ALL

SELECT
    'Failed tasks last hour',
    COUNT(*)::text
FROM prayer_tasks
WHERE status = 'failed'
    AND created_at >= NOW() - INTERVAL '1 hour'

UNION ALL

SELECT
    'Active users with notifications enabled',
    COUNT(*)::text
FROM users
WHERE is_active = true

UNION ALL

SELECT
    'Users registered today',
    COUNT(*)::text
FROM users
WHERE created_at >= CURRENT_DATE

UNION ALL

SELECT
    'Reading confirmations today',
    COUNT(*)::text
FROM user_confirmed_read
WHERE read_at >= CURRENT_DATE;
