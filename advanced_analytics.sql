-- ============================================
-- QURAN HABIT BOT - ADVANCED ANALYTICS
-- Продвинутая аналитика, предиктивные запросы, ML-подобные паттерны
-- ============================================

-- ============================================
-- 1. PREDICTIVE ANALYTICS
-- ============================================

-- Прогноз времени до завершения Корана для каждого пользователя
WITH user_stats AS (
    SELECT
        u.id,
        u.city,
        u.language,
        u.last_page,
        u.created_at,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_active,
        COUNT(ucr.id) as total_confirmations,
        COALESCE(SUM(ucr.pages_read), 0) as total_pages_read
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.id, u.city, u.language, u.last_page, u.created_at
)
SELECT
    id,
    city,
    language,
    last_page,
    total_confirmations,
    ROUND(last_page::numeric / NULLIF(days_active, 0), 2) as pages_per_day,
    604 - last_page as pages_remaining,
    CASE
        WHEN days_active > 0 AND last_page > 0 THEN
            CEIL((604 - last_page)::numeric / NULLIF(last_page::numeric / days_active, 0))
        ELSE NULL
    END as estimated_days_to_completion,
    CASE
        WHEN days_active > 0 AND last_page > 0 THEN
            CURRENT_DATE + CEIL((604 - last_page)::numeric / NULLIF(last_page::numeric / days_active, 0))::int
        ELSE NULL
    END as estimated_completion_date
FROM user_stats
WHERE last_page < 604 AND days_active > 7
ORDER BY estimated_days_to_completion NULLS LAST
LIMIT 50;

-- Прогноз churn (вероятность ухода пользователя)
WITH user_activity AS (
    SELECT
        u.id,
        u.city,
        u.is_active,
        u.created_at,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_since_registration,
        MAX(ucr.read_at) as last_activity,
        EXTRACT(DAY FROM NOW() - MAX(ucr.read_at))::int as days_since_last_activity,
        COUNT(ucr.id) as total_reads,
        AVG(ucr.pages_read::numeric / NULLIF(ucr.pages_received, 0)) as avg_completion_rate
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.id, u.city, u.is_active, u.created_at
)
SELECT
    id,
    city,
    is_active,
    days_since_registration,
    days_since_last_activity,
    total_reads,
    ROUND(avg_completion_rate * 100, 2) as avg_completion_pct,
    -- Churn score (0-100, higher = more likely to churn)
    LEAST(100, GREATEST(0,
        CASE
            WHEN last_activity IS NULL THEN 90
            ELSE
                (days_since_last_activity * 3) +
                (CASE WHEN total_reads < 5 THEN 30 ELSE 0 END) +
                (CASE WHEN avg_completion_rate < 0.5 THEN 20 ELSE 0 END) +
                (CASE WHEN is_active = false THEN 40 ELSE 0 END)
        END
    )) as churn_risk_score,
    CASE
        WHEN days_since_last_activity IS NULL THEN 'CRITICAL - Never active'
        WHEN days_since_last_activity > 30 THEN 'HIGH - 30+ days inactive'
        WHEN days_since_last_activity > 14 THEN 'MEDIUM - 14+ days inactive'
        WHEN days_since_last_activity > 7 THEN 'LOW - 7+ days inactive'
        ELSE 'SAFE - Active this week'
    END as churn_risk_category
FROM user_activity
WHERE days_since_registration > 7
ORDER BY churn_risk_score DESC
LIMIT 100;


-- ============================================
-- 2. RFM ANALYSIS (Recency, Frequency, Monetary value)
-- Адаптировано для reading habits: R = Recency, F = Frequency, M = Pages read
-- ============================================

WITH user_rfm AS (
    SELECT
        u.id,
        u.city,
        -- Recency (days since last read)
        COALESCE(EXTRACT(DAY FROM NOW() - MAX(ucr.read_at))::int, 999) as recency,
        -- Frequency (total confirmations)
        COUNT(ucr.id) as frequency,
        -- Magnitude (total pages read)
        COALESCE(SUM(ucr.pages_read), 0) as magnitude
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.id, u.city
),
rfm_scores AS (
    SELECT
        id,
        city,
        recency,
        frequency,
        magnitude,
        -- Recency score (5 = best, 1 = worst)
        NTILE(5) OVER (ORDER BY recency ASC) as r_score,
        -- Frequency score
        NTILE(5) OVER (ORDER BY frequency DESC) as f_score,
        -- Magnitude score
        NTILE(5) OVER (ORDER BY magnitude DESC) as m_score
    FROM user_rfm
)
SELECT
    id,
    city,
    recency as days_since_last_read,
    frequency as total_confirmations,
    magnitude as total_pages_read,
    r_score,
    f_score,
    m_score,
    (r_score + f_score + m_score) as combined_score,
    CASE
        WHEN r_score >= 4 AND f_score >= 4 AND m_score >= 4 THEN 'Champions'
        WHEN r_score >= 3 AND f_score >= 4 THEN 'Loyal Readers'
        WHEN r_score >= 4 AND f_score <= 2 THEN 'Recent Converts'
        WHEN r_score <= 2 AND f_score >= 4 THEN 'At Risk'
        WHEN r_score <= 2 AND f_score <= 2 THEN 'Lost'
        WHEN m_score >= 4 THEN 'High Volume'
        ELSE 'Regular Users'
    END as user_segment
FROM rfm_scores
ORDER BY combined_score DESC;


-- ============================================
-- 3. COHORT RETENTION ANALYSIS (Детальный)
-- ============================================

WITH user_cohorts AS (
    SELECT
        id,
        DATE_TRUNC('week', created_at) as cohort_week
    FROM users
),
cohort_activity AS (
    SELECT
        uc.cohort_week,
        FLOOR(EXTRACT(DAY FROM ucr.read_at - u.created_at) / 7)::int as weeks_since_registration,
        COUNT(DISTINCT u.id) as active_users
    FROM user_cohorts uc
    JOIN users u ON uc.id = u.id
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    WHERE ucr.read_at IS NOT NULL
    GROUP BY uc.cohort_week, weeks_since_registration
),
cohort_sizes AS (
    SELECT
        cohort_week,
        COUNT(*) as cohort_size
    FROM user_cohorts
    GROUP BY cohort_week
)
SELECT
    ca.cohort_week,
    cs.cohort_size,
    ca.weeks_since_registration as week_number,
    ca.active_users,
    ROUND(ca.active_users::numeric / cs.cohort_size * 100, 2) as retention_rate
FROM cohort_activity ca
JOIN cohort_sizes cs ON ca.cohort_week = cs.cohort_week
WHERE ca.cohort_week >= CURRENT_DATE - INTERVAL '12 weeks'
    AND ca.weeks_since_registration <= 12
ORDER BY ca.cohort_week DESC, ca.weeks_since_registration;


-- ============================================
-- 4. TIME SERIES ANALYSIS
-- ============================================

-- Moving average - скользящее среднее активности (7-дневное окно)
WITH daily_activity AS (
    SELECT
        DATE(read_at) as activity_date,
        COUNT(DISTINCT user_id) as daily_active_users,
        COUNT(*) as daily_confirmations,
        SUM(pages_read) as daily_pages
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE - 90
    GROUP BY DATE(read_at)
)
SELECT
    activity_date,
    daily_active_users,
    daily_confirmations,
    daily_pages,
    ROUND(AVG(daily_active_users) OVER (
        ORDER BY activity_date
        ROWS BETWEEN 6 PRECEDING AND CURRENT ROW
    ), 2) as ma7_active_users,
    ROUND(AVG(daily_pages) OVER (
        ORDER BY activity_date
        ROWS BETWEEN 6 PRECEDING AND CURRENT ROW
    ), 2) as ma7_pages
FROM daily_activity
ORDER BY activity_date DESC;

-- Trend analysis - рост/падение метрик
WITH weekly_metrics AS (
    SELECT
        DATE_TRUNC('week', read_at) as week,
        COUNT(DISTINCT user_id) as wau,
        COUNT(*) as confirmations,
        SUM(pages_read) as pages
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE - 180
    GROUP BY DATE_TRUNC('week', read_at)
)
SELECT
    week,
    wau,
    confirmations,
    pages,
    LAG(wau, 1) OVER (ORDER BY week) as prev_week_wau,
    ROUND(
        (wau - LAG(wau, 1) OVER (ORDER BY week))::numeric /
        NULLIF(LAG(wau, 1) OVER (ORDER BY week), 0) * 100,
        2
    ) as wau_growth_pct,
    ROUND(
        (pages - LAG(pages, 1) OVER (ORDER BY week))::numeric /
        NULLIF(LAG(pages, 1) OVER (ORDER BY week), 0) * 100,
        2
    ) as pages_growth_pct
FROM weekly_metrics
ORDER BY week DESC;


-- ============================================
-- 5. USER BEHAVIOR PATTERNS & CLUSTERING
-- ============================================

-- Кластеризация пользователей по поведенческим паттернам
WITH user_patterns AS (
    SELECT
        u.id,
        u.city,
        u.language,
        u.pages_per_prayer,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_registered,
        u.last_page,
        COUNT(ucr.id) as total_reads,
        COALESCE(AVG(ucr.pages_read), 0) as avg_pages_per_read,
        COALESCE(AVG(ucr.pages_read::numeric / NULLIF(ucr.pages_received, 0)), 0) as avg_completion_rate,
        COUNT(DISTINCT DATE(ucr.read_at)) as unique_days_read,
        -- Reading time preferences
        ARRAY_AGG(DISTINCT EXTRACT(HOUR FROM ucr.read_at)::int ORDER BY EXTRACT(HOUR FROM ucr.read_at)::int)
            FILTER (WHERE ucr.read_at IS NOT NULL) as preferred_hours
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    WHERE EXTRACT(DAY FROM NOW() - u.created_at) > 7
    GROUP BY u.id, u.city, u.language, u.pages_per_prayer, u.created_at, u.last_page
)
SELECT
    id,
    city,
    language,
    days_registered,
    total_reads,
    unique_days_read,
    ROUND(avg_pages_per_read, 2) as avg_pages_per_read,
    ROUND(avg_completion_rate * 100, 2) as avg_completion_pct,
    ROUND(unique_days_read::numeric / NULLIF(days_registered, 0) * 100, 2) as reading_frequency_pct,
    -- Behavior cluster classification
    CASE
        WHEN total_reads = 0 THEN 'Inactive'
        WHEN avg_completion_rate >= 0.9 AND unique_days_read::numeric / days_registered >= 0.7 THEN 'Super User - Consistent & Complete'
        WHEN avg_completion_rate >= 0.9 THEN 'Perfectionist - High Completion'
        WHEN unique_days_read::numeric / days_registered >= 0.7 THEN 'Consistent Reader'
        WHEN total_reads >= 50 AND avg_completion_rate < 0.5 THEN 'Quantity over Quality'
        WHEN avg_completion_rate >= 0.5 AND total_reads < 20 THEN 'Quality over Quantity'
        WHEN unique_days_read::numeric / days_registered < 0.3 THEN 'Sporadic Reader'
        ELSE 'Average User'
    END as behavior_cluster,
    preferred_hours
FROM user_patterns
ORDER BY total_reads DESC;


-- ============================================
-- 6. A/B TEST READY QUERIES
-- ============================================

-- Сравнение разных настроек pages_per_prayer
SELECT
    pages_per_prayer,
    COUNT(*) as users_count,
    ROUND(AVG(last_page), 0) as avg_progress,
    ROUND(AVG(EXTRACT(DAY FROM NOW() - created_at)::int), 0) as avg_days_active,
    COUNT(*) FILTER (WHERE is_active = true) as active_users,
    ROUND(
        COUNT(*) FILTER (WHERE is_active = true)::numeric / COUNT(*) * 100,
        2
    ) as retention_rate
FROM users
WHERE EXTRACT(DAY FROM NOW() - created_at) >= 30
GROUP BY pages_per_prayer
ORDER BY pages_per_prayer;

-- Language preference impact on engagement
SELECT
    language,
    COUNT(*) as users_count,
    ROUND(AVG(u.last_page), 0) as avg_progress,
    COUNT(ucr.id) / NULLIF(COUNT(DISTINCT u.id), 0) as avg_reads_per_user,
    ROUND(AVG(ucr.pages_read), 2) as avg_pages_per_read,
    COUNT(*) FILTER (WHERE u.is_active = true) as active_users,
    ROUND(
        COUNT(*) FILTER (WHERE u.is_active = true)::numeric / COUNT(*) * 100,
        2
    ) as retention_rate
FROM users u
LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
GROUP BY language
ORDER BY users_count DESC;


-- ============================================
-- 7. ANOMALY DETECTION
-- ============================================

-- Аномальная активность - выбросы по Z-score
WITH user_daily_pages AS (
    SELECT
        user_id,
        DATE(read_at) as read_date,
        SUM(pages_read) as daily_pages
    FROM user_confirmed_read
    WHERE read_at >= CURRENT_DATE - 30
    GROUP BY user_id, DATE(read_at)
),
stats AS (
    SELECT
        AVG(daily_pages) as mean_pages,
        STDDEV(daily_pages) as stddev_pages
    FROM user_daily_pages
)
SELECT
    udp.user_id,
    u.city,
    udp.read_date,
    udp.daily_pages,
    ROUND(s.mean_pages, 2) as avg_daily_pages,
    ROUND((udp.daily_pages - s.mean_pages) / NULLIF(s.stddev_pages, 0), 2) as z_score,
    CASE
        WHEN ABS((udp.daily_pages - s.mean_pages) / NULLIF(s.stddev_pages, 0)) > 3 THEN 'Extreme Anomaly'
        WHEN ABS((udp.daily_pages - s.mean_pages) / NULLIF(s.stddev_pages, 0)) > 2 THEN 'Moderate Anomaly'
        ELSE 'Normal'
    END as anomaly_level
FROM user_daily_pages udp
CROSS JOIN stats s
JOIN users u ON udp.user_id = u.id
WHERE ABS((udp.daily_pages - s.mean_pages) / NULLIF(s.stddev_pages, 0)) > 2
ORDER BY ABS((udp.daily_pages - s.mean_pages) / NULLIF(s.stddev_pages, 0)) DESC;


-- ============================================
-- 8. PRAYER-SPECIFIC INSIGHTS
-- ============================================

-- Корреляция между enabled prayers и прогрессом
WITH prayer_analysis AS (
    SELECT
        u.id,
        u.enabled_prayers_mask,
        -- Count enabled prayers
        (CASE WHEN u.enabled_prayers_mask & 1 > 0 THEN 1 ELSE 0 END +
         CASE WHEN u.enabled_prayers_mask & 2 > 0 THEN 1 ELSE 0 END +
         CASE WHEN u.enabled_prayers_mask & 4 > 0 THEN 1 ELSE 0 END +
         CASE WHEN u.enabled_prayers_mask & 8 > 0 THEN 1 ELSE 0 END +
         CASE WHEN u.enabled_prayers_mask & 16 > 0 THEN 1 ELSE 0 END) as prayers_enabled_count,
        u.last_page,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_active,
        COUNT(ucr.id) as total_reads
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    WHERE EXTRACT(DAY FROM NOW() - u.created_at) >= 30
    GROUP BY u.id, u.enabled_prayers_mask, u.last_page, u.created_at
)
SELECT
    prayers_enabled_count as num_prayers_enabled,
    COUNT(*) as users_count,
    ROUND(AVG(last_page), 0) as avg_progress,
    ROUND(AVG(total_reads), 0) as avg_total_reads,
    ROUND(AVG(last_page::numeric / NULLIF(days_active, 0)), 2) as avg_pages_per_day
FROM prayer_analysis
GROUP BY prayers_enabled_count
ORDER BY prayers_enabled_count;

-- Success rate по времени суток для каждой молитвы
WITH prayer_success AS (
    SELECT
        prayer_name,
        EXTRACT(HOUR FROM scheduled_time) as hour,
        COUNT(*) as total,
        COUNT(*) FILTER (WHERE status = 'completed') as completed
    FROM prayer_tasks
    WHERE created_at >= CURRENT_DATE - 30
    GROUP BY prayer_name, EXTRACT(HOUR FROM scheduled_time)
)
SELECT
    prayer_name,
    hour,
    total,
    completed,
    ROUND(completed::numeric / NULLIF(total, 0) * 100, 2) as success_rate
FROM prayer_success
WHERE total >= 10
ORDER BY prayer_name, hour;


-- ============================================
-- 9. GEOGRAPHIC ANALYSIS
-- ============================================

-- Топ города по метрикам engagement
WITH city_metrics AS (
    SELECT
        u.city,
        COUNT(DISTINCT u.id) as total_users,
        COUNT(DISTINCT u.id) FILTER (WHERE u.is_active = true) as active_users,
        ROUND(AVG(u.last_page), 0) as avg_progress,
        COUNT(ucr.id) as total_reads,
        COALESCE(SUM(ucr.pages_read), 0) as total_pages,
        COUNT(DISTINCT DATE(ucr.read_at)) as active_days
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.city
)
SELECT
    city,
    total_users,
    active_users,
    ROUND(active_users::numeric / total_users * 100, 2) as active_rate_pct,
    avg_progress,
    total_reads,
    total_pages,
    ROUND(total_reads::numeric / total_users, 2) as reads_per_user,
    ROUND(total_pages::numeric / total_users, 2) as pages_per_user,
    ROUND(total_reads::numeric / NULLIF(active_days, 0), 2) as reads_per_active_day
FROM city_metrics
WHERE total_users >= 3
ORDER BY total_pages DESC
LIMIT 20;


-- ============================================
-- 10. LIFETIME VALUE SIMULATION
-- ============================================

-- Предсказание "Lifetime pages read" для каждого пользователя
WITH user_trajectory AS (
    SELECT
        u.id,
        u.city,
        u.created_at,
        EXTRACT(DAY FROM NOW() - u.created_at)::int as days_active,
        u.last_page,
        COUNT(ucr.id) as total_reads,
        COALESCE(SUM(ucr.pages_read), 0) as total_pages_read,
        u.is_active
    FROM users u
    LEFT JOIN user_confirmed_read ucr ON u.id = ucr.user_id
    GROUP BY u.id, u.city, u.created_at, u.last_page, u.is_active
)
SELECT
    id,
    city,
    days_active,
    last_page,
    total_reads,
    total_pages_read,
    is_active,
    ROUND(total_pages_read::numeric / NULLIF(days_active, 0), 2) as pages_per_day,
    -- Прогноз lifetime value (предполагаем 365 дней активности)
    CASE
        WHEN is_active = true AND days_active > 0 THEN
            ROUND((total_pages_read::numeric / days_active) * 365, 0)
        ELSE total_pages_read
    END as estimated_lifetime_pages,
    -- Estimated hatm (complete Quran readings) в lifetime
    CASE
        WHEN is_active = true AND days_active > 0 THEN
            ROUND((total_pages_read::numeric / days_active) * 365 / 604, 2)
        ELSE ROUND(total_pages_read::numeric / 604, 2)
    END as estimated_lifetime_hatm
FROM user_trajectory
WHERE days_active > 7
ORDER BY estimated_lifetime_pages DESC NULLS LAST
LIMIT 100;
