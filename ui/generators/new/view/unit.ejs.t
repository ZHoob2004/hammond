---
to: "src/router/views/<%= h.changeCase.kebab(name) %>.unit.js"
---
<%
  const fileName = h.changeCase.kebab(name)
  const importName = h.changeCase.pascal(fileName)
%>import <%= importName %> from './<%= fileName %>.vue'

describe('@views/<%= fileName %>', () => {
  it('is a valid view', () => {
    expect(typeof <%= importName %>.render).toBe('function')
    expect(<%= importName %>.components.Layout).toBeDefined()
  })
})
