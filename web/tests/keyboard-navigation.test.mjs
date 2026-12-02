// 中文说明：验证空间方向导航优先同一行或列，不会反向跳转或在边界绕回。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadSourceModule } from './source-module.mjs';
const { findDirectionalTarget, isNativeKeyboardTarget } = await loadSourceModule('../src/keyboard-navigation.ts');
const rect = (left, top, width = 40, height = 30) => ({ left, top, right: left + width, bottom: top + height });

test('复选框和按钮允许方向导航，文字、单选与范围输入保留原生方向键', () => {
  for (const [type, expected] of [['checkbox', false], ['button', false], ['submit', false], ['reset', false], ['image', false], ['text', true], ['search', true], ['number', true], ['date', true], ['radio', true], ['range', true]]) {
    const target = { closest: selector => selector === 'input' ? { type } : null };
    assert.equal(isNativeKeyboardTarget(target), expected, type);
  }
  assert.equal(isNativeKeyboardTarget(null), false);
});

test('左右跨区域时优先同一行的最近控件', () => {
  const origin = rect(100, 100);
  const targets = [rect(170, 10), rect(220, 100), rect(300, 100), rect(10, 100)];
  assert.equal(findDirectionalTarget(origin, targets, 'ArrowRight'), 1);
  assert.equal(findDirectionalTarget(origin, targets, 'ArrowLeft'), 3);
});

test('上下在同一列移动，位置相同时选择更近的中心', () => {
  const origin = rect(100, 100);
  assert.equal(findDirectionalTarget(origin, [rect(300, 145), rect(100, 180), rect(100, 230)], 'ArrowDown'), 1);
  assert.equal(findDirectionalTarget(origin, [rect(105, 50), rect(80, 50)], 'ArrowUp'), 0);
});

test('没有正对的控件时使用最近的斜向控件，边界不绕回', () => {
  assert.equal(findDirectionalTarget(rect(100, 100), [rect(170, 180), rect(200, 300)], 'ArrowRight'), 0);
  for (const direction of ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']) {
    assert.equal(findDirectionalTarget(rect(100, 100), [rect(100, 100)], direction), -1);
    assert.equal(findDirectionalTarget(rect(100, 100), [], direction), -1);
  }
});
