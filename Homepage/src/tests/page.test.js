import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/svelte';
import Page from '../routes/+page.svelte';

describe('+page.svelte', () => {
    it('renders without throwing', () => {
        const { container } = render(Page);
        expect(container).toBeTruthy();
    });

    it('renders the page skeleton', () => {
        const { container } = render(Page);
        expect(container.querySelector('h1')).toBeTruthy();
        expect(container.querySelector('main')).toBeTruthy();
    });

    it('renders the contact section with all four links', () => {
        const { container } = render(Page);
        const contact = container.querySelector('.contact-section');
        expect(contact).toBeTruthy();
        expect(contact.textContent).toContain('Get in touch');
        expect(contact.querySelector('a[href="mailto:alex@see5.ch"]')).toBeTruthy();
        expect(contact.querySelector('a[href="https://github.com/keinstein0"]')).toBeTruthy();
        expect(
            contact.querySelector('a[href="https://matrix.to/#/@keinstein:matrix.keinstein0.ch"]'),
        ).toBeTruthy();
        expect(contact.querySelectorAll('.contact-item')).toHaveLength(4);
    });
});
