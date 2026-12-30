import { el, clearChildren, escapeHtml, syncScrollLock } from '../core/dom.js';
import { renderPosSkeletons, renderTableRowsSkeletons } from '../ui/skeletons.js';

describe('Safe DOM & XSS Neutralization', () => {
    test('el() neutralizes XSS payloads via textContent', () => {
        // Arrange
        const malicious = '<img src=x onerror="window.__xss=true"><script>alert(1)</script>';

        // Act
        const node = el('td', { text: malicious });

        // Assert
        expect(node.children.length).toBe(0);
        expect(node.textContent).toBe(malicious);
        expect(window.__xss).toBeUndefined();
    });

    test('escapeHtml escapes special HTML characters', () => {
        // Arrange & Act
        const escaped = escapeHtml(`<a href="x" onclick='y'>&</a>`);

        // Assert
        expect(escaped).toBe('&lt;a href=&quot;x&quot; onclick=&#39;y&#39;&gt;&amp;&lt;/a&gt;');
    });

    test('skeleton builders render accessible placeholders and clearChildren resets cleanly', () => {
        // Arrange
        const grid = document.createElement('div');
        const tbody = document.createElement('tbody');

        // Act
        renderPosSkeletons(grid, 4);
        renderTableRowsSkeletons(tbody, 3, 5);

        // Assert
        expect(grid.children.length).toBe(4);
        expect(tbody.children.length).toBe(3);
        expect(tbody.children[0].children.length).toBe(5);

        clearChildren(grid);
        expect(grid.children.length).toBe(0);
    });

    test('syncScrollLock locks background scroll while any modal or overlay is open', () => {
        // Arrange
        document.body.innerHTML = '';
        const modalA = el('div', { className: 'modal hidden' });
        const modalB = el('div', { className: 'sidebar-overlay' });
        document.body.appendChild(modalA);
        document.body.appendChild(modalB);

        // Act & Assert: all closed -> unlocked
        expect(syncScrollLock(document)).toBe(false);
        expect(document.documentElement.classList.contains('scroll-locked')).toBe(false);
        expect(document.body.classList.contains('scroll-locked')).toBe(false);

        // Act & Assert: open both -> locked
        modalA.classList.remove('hidden');
        modalB.classList.add('open');
        expect(syncScrollLock(document)).toBe(true);
        expect(document.documentElement.classList.contains('scroll-locked')).toBe(true);
        expect(document.body.classList.contains('scroll-locked')).toBe(true);

        // Act & Assert: close one while other remains open -> still locked
        modalA.classList.add('hidden');
        expect(syncScrollLock(document)).toBe(true);
        expect(document.body.classList.contains('scroll-locked')).toBe(true);

        // Act & Assert: close last -> unlocked
        modalB.classList.remove('open');
        expect(syncScrollLock(document)).toBe(false);
        expect(document.documentElement.classList.contains('scroll-locked')).toBe(false);
        expect(document.body.classList.contains('scroll-locked')).toBe(false);
    });
});
