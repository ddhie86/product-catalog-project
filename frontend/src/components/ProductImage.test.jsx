// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import ProductImage from './ProductImage.jsx';

it('shows the fallback when the image source is empty', () => {
  render(<ProductImage src="" alt="Produk contoh" />);

  expect(screen.getByRole('img', { name: 'Produk contoh' })).toHaveTextContent('Gambar produk tidak tersedia');
  expect(screen.queryByRole('img', { name: 'Produk contoh' }).querySelector('img')).toBeNull();
});

it('replaces a broken image with the fallback without retrying the broken source', () => {
  const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
  render(<ProductImage src="https://example.com/broken.webp" alt="Produk contoh" />);

  const image = screen.getByRole('img', { name: 'Produk contoh' });
  expect(image).toHaveAttribute('referrerpolicy', 'no-referrer');
  fireEvent.error(image);

  const fallback = screen.getByRole('img', { name: 'Produk contoh' });
  expect(fallback).toHaveTextContent('Gambar produk tidak tersedia');
  expect(fallback.querySelector('img')).toBeNull();
  expect(errorSpy).toHaveBeenCalledWith('[ProductImage] Failed to load image', {
    src: 'https://example.com/broken.webp',
    alt: 'Produk contoh',
  });
  errorSpy.mockRestore();
});

it('retries a failed Drive image using its thumbnail URL', () => {
  const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
  render(
    <ProductImage
      src="https://drive.google.com/uc?export=view&id=drive-file-1"
      alt="Kopi Arabika"
    />,
  );

  fireEvent.error(screen.getByRole('img', { name: 'Kopi Arabika' }));

  expect(screen.getByRole('img', { name: 'Kopi Arabika' })).toHaveAttribute(
    'src',
    'https://drive.google.com/thumbnail?id=drive-file-1&sz=w1200',
  );

  fireEvent.error(screen.getByRole('img', { name: 'Kopi Arabika' }));

  expect(screen.getByRole('img', { name: 'Kopi Arabika' })).toHaveTextContent('Gambar produk tidak tersedia');
  expect(errorSpy).toHaveBeenCalledTimes(2);
  errorSpy.mockRestore();
});
