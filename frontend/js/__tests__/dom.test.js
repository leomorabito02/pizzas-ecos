import { el, clearChildren, escapeHtml } from '../core/dom.js';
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
});
