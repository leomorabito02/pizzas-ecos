(function () {
    try {
        const saved = window.localStorage.getItem('ecos:pref:theme');
        if (saved === '"dark"' || saved === 'dark') {
            document.documentElement.dataset.theme = 'dark';
            const meta = document.querySelector('meta[name="theme-color"]');
            if (meta) meta.setAttribute('content', '#0b1120');
        }
    } catch (_) {
        // Ignore storage restrictions
    }
})();
